package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nimbus/backend/internal/models"
	"github.com/nimbus/backend/internal/repository"
	svc "github.com/nimbus/backend/internal/services"
	widgettypes "github.com/nimbus/backend/internal/widgets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeWidgetAdmin stands in for the widget service: the real widget types
// and their validation, over the fake data
type fakeWidgetAdmin struct {
	// The MCP server calls it from its own goroutines
	mu        sync.Mutex
	data      *fakeData
	asAdmin   []bool
	created   []*models.Widget
	updated   map[string]*models.WidgetRequest
	deleted   []string
	refreshed []string
	// What Refresh and Delete answer, when set
	fail error
}

func (f *fakeWidgetAdmin) Types(isAdmin bool) []widgettypes.Meta {
	types := widgettypes.Types()
	if !isAdmin {
		types = slices.DeleteFunc(types, func(meta widgettypes.Meta) bool { return meta.AdminOnly })
	}
	return types
}

func (f *fakeWidgetAdmin) Create(_ context.Context, userID string, isAdmin bool, req *models.WidgetRequest) (*models.Widget, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asAdmin = append(f.asAdmin, isAdmin)
	widgetType, ok := widgettypes.Get(req.Type)
	if !ok {
		return nil, &svc.ValidationError{Message: "Unknown widget type"}
	}
	config, err := widgetType.Validate(req.Config)
	if err != nil {
		return nil, &svc.ValidationError{Message: err.Error()}
	}
	widget := &models.Widget{
		ID: "wid-new", UserID: userID, Type: req.Type, GroupID: req.GroupID, IntegrationID: req.IntegrationID,
		Config: config, CardSize: widgetType.Meta().DefaultSize, RefreshSeconds: 300, Enabled: true,
	}
	if req.Title != nil {
		widget.Title = *req.Title
	}
	if req.CardSize != nil {
		widget.CardSize = *req.CardSize
	}
	if req.RefreshSeconds != nil {
		widget.RefreshSeconds = *req.RefreshSeconds
	}
	f.created = append(f.created, widget)
	return widget, nil
}

func (f *fakeWidgetAdmin) own(userID, id string) (*models.Widget, error) {
	for i := range f.data.widgets[userID] {
		if f.data.widgets[userID][i].ID == id {
			return &f.data.widgets[userID][i], nil
		}
	}
	return nil, repository.ErrWidgetNotFound
}

func (f *fakeWidgetAdmin) Update(_ context.Context, id, userID string, isAdmin bool, req *models.WidgetRequest) (*models.Widget, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asAdmin = append(f.asAdmin, isAdmin)
	stored, err := f.own(userID, id)
	if err != nil {
		return nil, err
	}
	if f.updated == nil {
		f.updated = map[string]*models.WidgetRequest{}
	}
	f.updated[id] = req
	widget := *stored
	if req.Title != nil {
		widget.Title = *req.Title
	}
	if len(req.Config) > 0 {
		widget.Config = req.Config
	}
	if req.Enabled != nil {
		widget.Enabled = *req.Enabled
	}
	if req.RefreshSeconds != nil {
		widget.RefreshSeconds = *req.RefreshSeconds
	}
	if req.GroupID != nil {
		widget.GroupID = req.GroupID
	}
	return &widget, nil
}

func (f *fakeWidgetAdmin) Delete(_ context.Context, id, userID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.own(userID, id); err != nil {
		return err
	}
	if f.fail != nil {
		return f.fail
	}
	f.deleted = append(f.deleted, id)
	return nil
}

func (f *fakeWidgetAdmin) Refresh(_ context.Context, id, userID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.own(userID, id); err != nil {
		return err
	}
	if f.fail != nil {
		return f.fail
	}
	f.refreshed = append(f.refreshed, id)
	return nil
}

// seen is what the fake was asked to do, for a test that called it through
// the MCP server
func (f *fakeWidgetAdmin) seen() (created int, updated map[string]models.WidgetRequest, deleted []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	updated = map[string]models.WidgetRequest{}
	for id, request := range f.updated {
		updated[id] = *request
	}
	return len(f.created), updated, slices.Clone(f.deleted)
}

func newWidgetTools() (*tools, *fakeWidgetAdmin) {
	data := newFakeData()
	admin := &fakeWidgetAdmin{data: data}
	deps := data.deps()
	deps.WidgetAdmin = admin
	return &tools{deps}, admin
}

func TestListWidgetTypes(t *testing.T) {
	tools, _ := newWidgetTools()
	// Reading the types needs no more than the mcp scope
	_, out, err := tools.listWidgetTypes(context.Background(), requestAs(alice, models.ScopeMCP), noInput{})
	require.NoError(t, err)

	byType := map[string]WidgetTypeInfo{}
	for _, info := range out.Types {
		byType[info.Type] = info
	}
	trakt, ok := byType["trakt"]
	require.True(t, ok)
	assert.Equal(t, []string{"trakt"}, trakt.Integrations)
	assert.Equal(t, 3600, trakt.RefreshSeconds)
	assert.Equal(t, 900, trakt.MinRefreshSeconds)
	config, ok := trakt.DefaultConfig.(map[string]any)
	require.True(t, ok)
	assert.EqualValues(t, 6, config["limit"])
	assert.Equal(t, false, config["hide_posters"])
	assert.Contains(t, byType, "clock")
	assert.Empty(t, byType["clock"].Integrations)
	// What only an admin sets up is not offered here, whoever asks
	for _, adminOnly := range []string{"custom_api", "action", "docker_containers", "system_stats"} {
		assert.NotContains(t, byType, adminOnly)
	}

	// Nobody without a verified token
	_, _, err = tools.listWidgetTypes(context.Background(), &mcp.CallToolRequest{}, noInput{})
	assert.Error(t, err)
}

func TestAddWidget(t *testing.T) {
	tools, admin := newWidgetTools()
	ctx := context.Background()
	write := requestAs(alice, models.ScopeMCP, models.ScopeWriteServices)

	// The mcp scope alone is read-only
	_, _, err := tools.addWidget(ctx, requestAs(alice, models.ScopeMCP, models.ScopeReadServices, models.ScopeReadWidgets), addWidgetInput{Type: "clock"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "write:services")
	assert.Empty(t, admin.created)

	// The only Proxmox integration is the one it reads through
	_, saved, err := tools.addWidget(ctx, write, addWidgetInput{
		Type: " proxmox ", Title: " Lab ", Group: "media", Config: map[string]any{"hide_storage": true}, RefreshSeconds: ptr(120), Size: "2x2",
	})
	require.NoError(t, err)
	require.Len(t, admin.created, 1)
	created := admin.created[0]
	assert.Equal(t, alice, created.UserID, "always the token's owner")
	assert.Equal(t, "proxmox", created.Type)
	assert.Equal(t, "Lab", created.Title)
	require.NotNil(t, created.IntegrationID)
	assert.Equal(t, "int-pve", *created.IntegrationID)
	require.NotNil(t, created.GroupID)
	assert.Equal(t, "grp-media", *created.GroupID)
	assert.Equal(t, []bool{false}, admin.asAdmin, "never as an admin")
	assert.Equal(t, WidgetSaved{
		ID: "wid-new", Key: "widget:wid-new", Type: "proxmox", Title: "Lab", Group: "grp-media", Integration: "int-pve",
		Config: map[string]any{"hide_stopped": false, "hide_storage": true}, Size: "2x2", RefreshSeconds: 120, Enabled: true,
	}, saved)

	// A widget without an integration, with the settings of its type
	_, saved, err = tools.addWidget(ctx, write, addWidgetInput{Type: "clock"})
	require.NoError(t, err)
	assert.Empty(t, saved.Integration)
	assert.Empty(t, saved.Group)
	assert.NotNil(t, saved.Config)
	require.Len(t, admin.created, 2)
	assert.Nil(t, admin.created[1].IntegrationID)

	// By name or by ID when there are two of a kind, and never a guess
	admin.data.integrations[alice] = append(admin.data.integrations[alice],
		models.Integration{ID: "int-pve-2", UserID: alice, Kind: "proxmox", Name: "Second node"},
		models.Integration{ID: "int-trakt", UserID: alice, Kind: "trakt", Name: "Trakt"})
	_, _, err = tools.addWidget(ctx, write, addWidgetInput{Type: "proxmox"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "2 integrations fit this widget")
	assert.Contains(t, err.Error(), "int-pve-2 (proxmox: Second node)")
	_, saved, err = tools.addWidget(ctx, write, addWidgetInput{Type: "proxmox", Integration: "second NODE"})
	require.NoError(t, err)
	assert.Equal(t, "int-pve-2", saved.Integration)
	_, saved, err = tools.addWidget(ctx, write, addWidgetInput{Type: "proxmox", Integration: "int-pve"})
	require.NoError(t, err)
	assert.Equal(t, "int-pve", saved.Integration)
	// A kind names it when there is one of it
	_, saved, err = tools.addWidget(ctx, write, addWidgetInput{Type: "trakt", Integration: "trakt", Config: map[string]any{"limit": 10}})
	require.NoError(t, err)
	assert.Equal(t, "int-trakt", saved.Integration)
	assert.EqualValues(t, 10, saved.Config.(map[string]any)["limit"])
	added := len(admin.created)

	// What the type refuses comes back in its own words
	_, _, err = tools.addWidget(ctx, write, addWidgetInput{Type: "trakt", Config: map[string]any{"limit": 99}})
	assert.EqualError(t, err, "a list has 3 to 15 rows")

	for name, bad := range map[string]addWidgetInput{
		"no type":             {},
		"unknown type":        {Type: "nope"},
		"an admin's type":     {Type: "custom_api"},
		"unknown group":       {Type: "clock", Group: "Nope"},
		"unknown integration": {Type: "proxmox", Integration: "Nope"},
		"bob's integration":   {Type: "proxmox", Integration: "int-bob"},
	} {
		_, _, err = tools.addWidget(ctx, write, bad)
		assert.Error(t, err, name)
	}
	assert.Len(t, admin.created, added)

	// No integration of the kind: the user adds it, with its credential
	admin.data.integrations[alice] = nil
	_, _, err = tools.addWidget(ctx, write, addWidgetInput{Type: "trakt"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "kind trakt and there is none")
	assert.Contains(t, err.Error(), "never goes through here")
}

func TestAddWidget_LockedDashboard(t *testing.T) {
	tools, admin := newWidgetTools()
	tools.deps.Locked = func(userID string) bool { return userID == alice }
	write := requestAs(alice, models.ScopeMCP, models.ScopeWriteServices)
	ctx := context.Background()

	_, _, err := tools.addWidget(ctx, write, addWidgetInput{Type: "clock"})
	assert.EqualError(t, err, dashboardLocked)
	_, _, err = tools.updateWidget(ctx, write, updateWidgetInput{Widget: "clock", Enabled: ptr(false)})
	assert.EqualError(t, err, dashboardLocked)
	_, _, err = tools.refreshWidget(ctx, write, widgetRefInput{Widget: "clock"})
	assert.EqualError(t, err, dashboardLocked)
	_, _, err = tools.deleteWidget(ctx, write, deleteWidgetInput{Widget: "clock", Confirm: "clock"})
	assert.EqualError(t, err, dashboardLocked)
	assert.Empty(t, admin.created)
	assert.Empty(t, admin.updated)
	assert.Empty(t, admin.refreshed)
	assert.Empty(t, admin.deleted)
}

func TestUpdateWidget(t *testing.T) {
	tools, admin := newWidgetTools()
	ctx := context.Background()
	write := requestAs(alice, models.ScopeMCP, models.ScopeWriteServices)

	_, _, err := tools.updateWidget(ctx, requestAs(alice, models.ScopeMCP), updateWidgetInput{Widget: "Home", Enabled: ptr(false)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "write:services")
	assert.Empty(t, admin.updated)

	// By its title. The settings given go over the stored ones
	_, saved, err := tools.updateWidget(ctx, write, updateWidgetInput{
		Widget: "home", Title: ptr(" Outside "), Config: map[string]any{"units": "imperial"}, RefreshSeconds: ptr(900), Group: ptr("Media"), Enabled: ptr(false),
	})
	require.NoError(t, err)
	request := admin.updated["wid-weather"]
	require.NotNil(t, request)
	assert.Equal(t, "Outside", *request.Title)
	assert.JSONEq(t, `{"city":"Utrecht","units":"imperial"}`, string(request.Config))
	assert.Equal(t, "grp-media", *request.GroupID)
	assert.Equal(t, 900, *request.RefreshSeconds)
	assert.False(t, *request.Enabled)
	assert.Empty(t, request.Type, "the type of a widget does not change")
	assert.Nil(t, request.IntegrationID)
	assert.Equal(t, "wid-weather", saved.ID)
	assert.Equal(t, "Outside", saved.Title)
	assert.False(t, saved.Enabled)
	assert.Equal(t, []bool{false}, admin.asAdmin, "never as an admin")

	// By its type when only one has it. Nothing given, nothing sent
	_, _, err = tools.updateWidget(ctx, write, updateWidgetInput{Widget: "clock", Size: "1x1"})
	require.NoError(t, err)
	request = admin.updated["wid-clock"]
	require.NotNil(t, request)
	assert.Equal(t, "1x1", *request.CardSize)
	assert.Nil(t, request.Title)
	assert.Nil(t, request.GroupID)
	assert.Empty(t, request.Config)
	assert.Nil(t, request.Enabled)

	// An empty text takes it out of its group and off its integration
	_, _, err = tools.updateWidget(ctx, write, updateWidgetInput{Widget: "wid-clock", Group: ptr(""), Integration: ptr(" ")})
	require.NoError(t, err)
	request = admin.updated["wid-clock"]
	assert.Equal(t, "", *request.GroupID)
	assert.Equal(t, "", *request.IntegrationID)
	_, _, err = tools.updateWidget(ctx, write, updateWidgetInput{Widget: "wid-clock", Integration: ptr("Proxmox")})
	require.NoError(t, err)
	assert.Equal(t, "int-pve", *admin.updated["wid-clock"].IntegrationID)
	changed := len(admin.updated)

	// Two of a type are told apart by ID
	admin.data.widgets[alice] = append(admin.data.widgets[alice], models.Widget{ID: "wid-clock-2", UserID: alice, Type: "clock", Enabled: true})
	_, _, err = tools.updateWidget(ctx, write, updateWidgetInput{Widget: "clock", Enabled: ptr(false)})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "2 widgets match")
	assert.Contains(t, err.Error(), "wid-clock-2 (clock)")

	for name, bad := range map[string]updateWidgetInput{
		"no widget":           {Enabled: ptr(false)},
		"unknown widget":      {Widget: "Nope", Enabled: ptr(false)},
		"bob's widget":        {Widget: "wid-bob", Enabled: ptr(false)},
		"bob's title":         {Widget: "Private", Enabled: ptr(false)},
		"unknown group":       {Widget: "Home", Group: ptr("Nope")},
		"unknown integration": {Widget: "Home", Integration: ptr("Nope")},
	} {
		_, _, err = tools.updateWidget(ctx, write, bad)
		assert.Error(t, err, name)
	}
	assert.Len(t, admin.updated, changed)
}

func TestRefreshWidget(t *testing.T) {
	tools, admin := newWidgetTools()
	ctx := context.Background()
	write := requestAs(alice, models.ScopeMCP, models.ScopeWriteServices)

	_, _, err := tools.refreshWidget(ctx, requestAs(alice, models.ScopeMCP), widgetRefInput{Widget: "Home"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "write:services")

	_, out, err := tools.refreshWidget(ctx, write, widgetRefInput{Widget: "Home"})
	require.NoError(t, err)
	assert.Equal(t, []string{"wid-weather"}, admin.refreshed)
	assert.Equal(t, "wid-weather", out.ID)
	assert.Contains(t, out.Note, "get_widget_data")

	// What the service refuses is said the way it is
	admin.fail = svc.ErrRefreshTooSoon
	_, _, err = tools.refreshWidget(ctx, write, widgetRefInput{Widget: "Home"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refreshed moments ago")
	admin.fail = &svc.ValidationError{Message: "This widget has no data to refresh"}
	_, _, err = tools.refreshWidget(ctx, write, widgetRefInput{Widget: "clock"})
	assert.EqualError(t, err, "This widget has no data to refresh")
	// And what breaks stays out of the answer
	admin.fail = errors.New("pq: connection refused to db.internal:5432")
	_, _, err = tools.refreshWidget(ctx, write, widgetRefInput{Widget: "clock"})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "db.internal")

	_, _, err = tools.refreshWidget(ctx, write, widgetRefInput{Widget: "wid-bob"})
	assert.Error(t, err)
	assert.Len(t, admin.refreshed, 1)
}

func TestDeleteWidget(t *testing.T) {
	tools, admin := newWidgetTools()
	ctx := context.Background()
	write := requestAs(alice, models.ScopeMCP, models.ScopeWriteServices)

	_, _, err := tools.deleteWidget(ctx, requestAs(alice, models.ScopeMCP), deleteWidgetInput{Widget: "Home", Confirm: "Home"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "write:services")

	// The name has to be repeated, exactly
	for _, confirm := range []string{"", "home", "weather", "wid-weather"} {
		_, _, err = tools.deleteWidget(ctx, write, deleteWidgetInput{Widget: "Home", Confirm: confirm})
		require.Error(t, err, confirm)
		assert.Contains(t, err.Error(), `"confirm" must be its exact name`)
	}
	assert.Empty(t, admin.deleted)

	_, out, err := tools.deleteWidget(ctx, write, deleteWidgetInput{Widget: "Home", Confirm: "Home"})
	require.NoError(t, err)
	assert.Equal(t, Deleted{Deleted: "Home", ID: "wid-weather"}, out)
	// A widget without a title goes by its type
	_, out, err = tools.deleteWidget(ctx, write, deleteWidgetInput{Widget: "wid-clock", Confirm: "clock"})
	require.NoError(t, err)
	assert.Equal(t, Deleted{Deleted: "clock", ID: "wid-clock"}, out)
	assert.Equal(t, []string{"wid-weather", "wid-clock"}, admin.deleted)

	_, _, err = tools.deleteWidget(ctx, write, deleteWidgetInput{Widget: "wid-bob", Confirm: "Private"})
	assert.Error(t, err)
	assert.Len(t, admin.deleted, 2)
}

func TestWidgetConfigKeepsItsShape(t *testing.T) {
	// The settings go to the service as the JSON object they came as
	tools, admin := newWidgetTools()
	write := requestAs(alice, models.ScopeMCP, models.ScopeWriteServices)
	_, _, err := tools.updateWidget(context.Background(), write, updateWidgetInput{Widget: "Home", Config: map[string]any{"nested": map[string]any{"a": []any{1.0, "b"}}}})
	require.NoError(t, err)
	var sent map[string]any
	require.NoError(t, json.Unmarshal(admin.updated["wid-weather"].Config, &sent))
	assert.Equal(t, map[string]any{"city": "Utrecht", "nested": map[string]any{"a": []any{1.0, "b"}}}, sent)
}

// The whole way, with an MCP client: the tools are offered, the SDK accepts
// what they take and return, and deleting is opt-in
func TestMCP_WidgetsWithSDKClient(t *testing.T) {
	server, rest := newManageTestServer(t, false)
	session := server.connect(t, server.token(t, alice, nil, models.ScopeMCP, models.ScopeWriteServices))
	ctx := context.Background()

	instructions := session.InitializeResult().Instructions
	assert.Contains(t, instructions, "add_widget")
	assert.NotContains(t, instructions, "Widgets can be read, not created")
	assert.NotContains(t, instructions, "delete_widget")

	listed, err := session.ListTools(ctx, nil)
	require.NoError(t, err)
	offered := map[string]bool{}
	for _, tool := range listed.Tools {
		offered[tool.Name] = true
		if tool.Name == "list_widget_types" {
			require.NotNil(t, tool.Annotations)
			assert.True(t, tool.Annotations.ReadOnlyHint)
		}
	}
	for _, name := range []string{"list_widget_types", "add_widget", "update_widget", "refresh_widget"} {
		assert.True(t, offered[name], name)
	}
	assert.False(t, offered["delete_widget"])

	var types WidgetTypes
	call(t, session, "list_widget_types", nil, &types)
	assert.NotEmpty(t, types.Types)

	var saved WidgetSaved
	call(t, session, "add_widget", map[string]any{
		"type": "proxmox", "title": "Lab", "group": "Media", "config": map[string]any{"hide_storage": true}, "refresh_seconds": 120,
	}, &saved)
	assert.Equal(t, "wid-new", saved.ID)
	assert.Equal(t, "int-pve", saved.Integration)
	assert.Equal(t, 120, saved.RefreshSeconds)
	created, _, _ := rest.widgets.seen()
	assert.Equal(t, 1, created)

	call(t, session, "update_widget", map[string]any{"widget": "Home", "enabled": false, "group": ""}, &saved)
	assert.False(t, saved.Enabled)
	_, updated, _ := rest.widgets.seen()
	require.Contains(t, updated, "wid-weather")
	require.NotNil(t, updated["wid-weather"].GroupID)
	assert.Equal(t, "", *updated["wid-weather"].GroupID)

	var refreshed WidgetRefreshed
	call(t, session, "refresh_widget", map[string]any{"widget": "Home"}, &refreshed)
	assert.Equal(t, "wid-weather", refreshed.ID)

	// A refusal is a tool error with the reason, not a broken call
	result := call(t, session, "add_widget", map[string]any{"type": "custom_api"}, nil)
	assert.Contains(t, errorText(t, result), "no widget type")

	// A token that only reads gets the tools and a no
	readOnly := server.connect(t, server.token(t, alice, nil, models.ScopeMCP, models.ScopeReadServices))
	result = call(t, readOnly, "add_widget", map[string]any{"type": "clock"}, nil)
	assert.Contains(t, errorText(t, result), "write:services")
	created, _, _ = rest.widgets.seen()
	assert.Equal(t, 1, created)

	// The structure says what type a widget is
	var structure Structure
	call(t, session, "get_structure", nil, &structure)
	var widgetTypes []string
	for _, tab := range structure.Tabs {
		for _, tile := range tab.Tiles {
			if tile.Kind == "widget" {
				widgetTypes = append(widgetTypes, tile.Type)
			}
		}
	}
	assert.Contains(t, widgetTypes, "weather")
}

func TestMCP_DeleteWidgetIsOptIn(t *testing.T) {
	server, rest := newManageTestServer(t, true)
	session := server.connect(t, server.token(t, alice, nil, models.ScopeMCP, models.ScopeWriteServices))
	assert.Contains(t, session.InitializeResult().Instructions, "delete_widget")

	result := call(t, session, "delete_widget", map[string]any{"widget": "Home", "confirm": "nope"}, nil)
	assert.Contains(t, errorText(t, result), "exact name")
	_, _, gone := rest.widgets.seen()
	assert.Empty(t, gone)

	var deleted Deleted
	call(t, session, "delete_widget", map[string]any{"widget": "Home", "confirm": "Home"}, &deleted)
	assert.Equal(t, Deleted{Deleted: "Home", ID: "wid-weather"}, deleted)
	_, _, gone = rest.widgets.seen()
	assert.Equal(t, []string{"wid-weather"}, gone)
}

// Without the widget service the tools are not offered, and the
// instructions still say widgets are read-only
func TestWidgetToolsNeedTheService(t *testing.T) {
	deps := newFakeData().deps()
	deps.API = func(*http.Request) (*http.Response, error) { return nil, errors.New("not called") }
	assert.Contains(t, personalInstructions(deps), "Widgets can be read, not created")
	assert.NotContains(t, personalInstructions(deps), "add_widget")

	deps.WidgetAdmin = &fakeWidgetAdmin{}
	assert.NotContains(t, personalInstructions(deps), "Widgets can be read, not created")
	assert.Contains(t, personalInstructions(deps), "add_widget")
	assert.NotContains(t, personalInstructions(deps), "delete_widget")
	deps.AllowDelete = true
	assert.Contains(t, personalInstructions(deps), "delete_widget")
	assert.Contains(t, personalInstructions(deps), "delete_service")

	server := newMCPTestServer(t)
	session := server.connect(t, server.token(t, alice, nil, models.ScopeMCP, models.ScopeWriteServices))
	list, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)
	for _, tool := range list.Tools {
		assert.NotContains(t, []string{"list_widget_types", "add_widget", "update_widget", "refresh_widget", "delete_widget"}, tool.Name)
	}
}
