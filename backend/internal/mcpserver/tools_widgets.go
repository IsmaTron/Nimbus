package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nimbus/backend/internal/models"
	"github.com/nimbus/backend/internal/repository"
	svc "github.com/nimbus/backend/internal/services"
	widgettypes "github.com/nimbus/backend/internal/widgets"
)

// Personal fork (docs/PERSONAL.md): tools that add, change, refresh and
// delete widgets. The REST API keeps widgets closed to tokens on purpose (a
// widget makes the server send requests, some with stored credentials), so
// these do not go through it like the tools of tools_manage.go: they call
// the widget service, which is what the API calls, and keep two limits of
// their own. They need a token with the mcp and write:services scopes, and
// they act as a user who is not an admin whoever owns the token: the types
// only an admin may set up (action buttons, custom APIs, Docker, system
// statistics) are added and configured in the web page. They are only there
// when Deps.WidgetAdmin is set.

// WidgetAdmin adds, changes, refreshes and deletes widgets: the widget
// service. Every method checks that the widget and what it points at are
// the user's.
type WidgetAdmin interface {
	Types(isAdmin bool) []widgettypes.Meta
	Create(ctx context.Context, userID string, isAdmin bool, req *models.WidgetRequest) (*models.Widget, error)
	Update(ctx context.Context, id, userID string, isAdmin bool, req *models.WidgetRequest) (*models.Widget, error)
	Delete(ctx context.Context, id, userID string) error
	Refresh(ctx context.Context, id, userID string) error
}

const widgetInstructions = `
- Widgets can be added and changed too: list_widget_types says which types there are, what settings each has and which kind of integration it reads through; add_widget, update_widget and refresh_widget do the rest. They work on the default board and need the write:services scope.
- A widget that reads through an integration needs one that already exists (list_integrations). Integrations hold credentials: the user adds them in Settings, never through here. Do not ask for a key, a token or a password.
- The types only an admin may set up (action buttons, custom APIs, Docker containers, system statistics) are not in list_widget_types: the user adds those in the web page.
- A new widget lands at the end of its tab. In a tab with a free layout, give it a cell and a size with set_layout afterwards.`

const widgetDeleteInstructions = `
- delete_widget deletes a widget for good. Use it only when the user asked to delete that very widget, and repeat its exact name in "confirm".`

const dashboardLocked = "this dashboard is managed by a configuration file and can't be changed from here"

// WidgetTypeInfo is a kind of widget and what it can be set up with
type WidgetTypeInfo struct {
	Type         string   `json:"type"`
	Name         string   `json:"name"`
	Category     string   `json:"category,omitempty"`
	DefaultSize  string   `json:"default_size,omitempty"`
	Sizes        []string `json:"sizes,omitempty" jsonschema:"card sizes it can have on the standard grid"`
	Integrations []string `json:"integration_kinds,omitempty" jsonschema:"kinds of integration it reads through; without any, it takes none"`
	Static       bool     `json:"static,omitempty" jsonschema:"true: it fetches nothing, so there is nothing to refresh"`
	// 0 means the pace every widget has unless told otherwise
	RefreshSeconds    int    `json:"refresh_seconds,omitempty" jsonschema:"how often it reads its data when not told otherwise"`
	MinRefreshSeconds int    `json:"min_refresh_seconds,omitempty" jsonschema:"the fastest it may read"`
	DefaultConfig     any    `json:"default_config,omitempty" jsonschema:"its settings when none are given; the keys are the options it has"`
	ConfigNeeded      string `json:"config_needed,omitempty" jsonschema:"why it can't be added without settings"`
}

// WidgetTypes is the answer of list_widget_types
type WidgetTypes struct {
	Types []WidgetTypeInfo `json:"types"`
}

// WidgetSaved is a widget after add_widget or update_widget
type WidgetSaved struct {
	ID             string `json:"id"`
	Key            string `json:"key" jsonschema:"widget:<id>; the name a free layout knows the tile by"`
	Type           string `json:"type"`
	Title          string `json:"title,omitempty"`
	Group          string `json:"group,omitempty" jsonschema:"ID of the tab or section it is in"`
	Integration    string `json:"integration,omitempty" jsonschema:"ID of the integration it reads through"`
	Config         any    `json:"config,omitempty" jsonschema:"its settings with secrets masked"`
	Size           string `json:"size,omitempty"`
	RefreshSeconds int    `json:"refresh_seconds,omitempty"`
	Enabled        bool   `json:"enabled"`
}

// WidgetRefreshed is the answer of refresh_widget
type WidgetRefreshed struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Note string `json:"note"`
}

type addWidgetInput struct {
	Type           string         `json:"type" jsonschema:"widget type, from list_widget_types"`
	Title          string         `json:"title,omitempty" jsonschema:"text over the widget; default: none"`
	Integration    string         `json:"integration,omitempty" jsonschema:"integration it reads through (ID, name or kind, from list_integrations); default: the only one of a kind the type takes"`
	Group          string         `json:"group,omitempty" jsonschema:"tab or section of the default board to put it in (name or ID); default: no group"`
	Config         map[string]any `json:"config,omitempty" jsonschema:"its settings; what is left out takes the default_config of the type"`
	RefreshSeconds *int           `json:"refresh_seconds,omitempty" jsonschema:"how often it reads its data, in seconds; default: the pace of the type"`
	Size           string         `json:"size,omitempty" jsonschema:"card size on the standard grid, one of the sizes of the type; default: its default_size"`
}

type updateWidgetInput struct {
	Widget         string         `json:"widget" jsonschema:"widget ID, title or, when only one has it, type"`
	Title          *string        `json:"title,omitempty" jsonschema:"new text over the widget; an empty text removes it"`
	Integration    *string        `json:"integration,omitempty" jsonschema:"integration it reads through (ID, name or kind)"`
	Group          *string        `json:"group,omitempty" jsonschema:"tab or section to move it to (name or ID); an empty text takes it out of its group"`
	Config         map[string]any `json:"config,omitempty" jsonschema:"settings to change: the keys given replace the stored ones and the rest stay"`
	RefreshSeconds *int           `json:"refresh_seconds,omitempty" jsonschema:"how often it reads its data, in seconds"`
	Size           string         `json:"size,omitempty" jsonschema:"card size on the standard grid"`
	Enabled        *bool          `json:"enabled,omitempty" jsonschema:"false stops it from reading its data and hides it"`
}

type widgetRefInput struct {
	Widget string `json:"widget" jsonschema:"widget ID, title or, when only one has it, type"`
}

type deleteWidgetInput struct {
	Widget  string `json:"widget" jsonschema:"widget ID, title or, when only one has it, type"`
	Confirm string `json:"confirm" jsonschema:"the exact name of the widget, to confirm: its title, or its type when it has none"`
}

func (t *tools) registerWidgets(server *mcp.Server) {
	if t.deps.WidgetAdmin == nil {
		return
	}
	no, yes := false, true
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_widget_types",
		Description: "The kinds of widget that can be added from here: what each one shows its data with, the kind of integration it reads through and its settings.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, t.listWidgetTypes)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "add_widget",
		Description: "Add a widget to the default board, at the end of its tab or section. Needs the write:services scope. In a tab with a free layout, place it with set_layout afterwards.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &no},
	}, t.addWidget)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_widget",
		Description: "Change a widget of the default board: its title, settings, integration, group, card size, how often it reads its data or whether it is on. Only what is given changes. Needs the write:services scope.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &no, IdempotentHint: true},
	}, t.updateWidget)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "refresh_widget",
		Description: "Make a widget read its data now instead of on its next turn. The data arrives a few seconds later: read it with get_widget_data. Needs the write:services scope.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &no, IdempotentHint: true},
	}, t.refreshWidget)

	if !t.deps.AllowDelete {
		return
	}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "delete_widget",
		Description: "Delete a widget of the default board for good, with its settings. There is no undo. Needs the write:services scope.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &yes},
	}, t.deleteWidget)
}

// widgetWriter is the caller of a tool that changes widgets: a token with
// write:services on a dashboard no configuration file has locked
func (t *tools) widgetWriter(req *mcp.CallToolRequest) (caller, error) {
	who, err := writer(req)
	if err != nil {
		return caller{}, err
	}
	if t.deps.Locked != nil && t.deps.Locked(who.userID) {
		return caller{}, errors.New(dashboardLocked)
	}
	return who, nil
}

// widgetError turns what the widget service refuses into what the assistant
// reads. A validation message is written for the user; anything else stays
// in the log.
func widgetError(action string, err error) error {
	var invalid *svc.ValidationError
	switch {
	case errors.As(err, &invalid):
		return errors.New(invalid.Message)
	case errors.Is(err, repository.ErrWidgetNotFound):
		return errors.New("that widget is not there any more")
	case errors.Is(err, svc.ErrRefreshTooSoon):
		return errors.New("this widget was refreshed moments ago; its data is as fresh as it gets")
	}
	return internalError(action, err)
}

// widgetName is what a widget is called on the board: its title, or its
// type when it has none
func widgetName(widget *models.Widget) string {
	if title := strings.TrimSpace(widget.Title); title != "" {
		return title
	}
	return widget.Type
}

func widgetSaved(widget *models.Widget) WidgetSaved {
	saved := WidgetSaved{
		ID:             widget.ID,
		Key:            "widget:" + widget.ID,
		Type:           widget.Type,
		Title:          widget.Title,
		Config:         widgettypes.StripURLSecrets(decodeJSON(widget.Config)),
		Size:           widget.CardSize,
		RefreshSeconds: widget.RefreshSeconds,
		Enabled:        widget.Enabled,
	}
	if widget.GroupID != nil {
		saved.Group = *widget.GroupID
	}
	if widget.IntegrationID != nil {
		saved.Integration = *widget.IntegrationID
	}
	return saved
}

// findWidget returns the caller's widget on their default board with the
// given ID or title, or the only one of the given type
func (t *tools) findWidget(ctx context.Context, userID, ref string) (*models.Widget, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, errors.New("a widget ID, title or type is required")
	}
	widgets, _, err := t.userWidgets(ctx, userID, "")
	if err != nil {
		return nil, err
	}
	if len(widgets) == 0 {
		return nil, errors.New("the dashboard has no widgets")
	}
	var titled, typed []models.Widget
	for i := range widgets {
		switch {
		case widgets[i].ID == ref:
			return &widgets[i], nil
		case strings.EqualFold(strings.TrimSpace(widgets[i].Title), ref):
			titled = append(titled, widgets[i])
		case strings.EqualFold(widgets[i].Type, ref):
			typed = append(typed, widgets[i])
		}
	}
	// A title is what the user reads; a type is only a way to say "the
	// clock" when there is one
	matches := titled
	if len(matches) == 0 {
		matches = typed
	}
	switch len(matches) {
	case 1:
		return &matches[0], nil
	case 0:
		return nil, fmt.Errorf("no widget %q; widgets: %s", ref, strings.Join(widgetLines(widgets), "; "))
	}
	return nil, fmt.Errorf("%d widgets match %q; use the ID: %s", len(matches), ref, strings.Join(widgetLines(matches), "; "))
}

func integrationLines(integrations []models.Integration) string {
	lines := make([]string, len(integrations))
	for i, integration := range integrations {
		lines[i] = integration.ID + " (" + integration.Kind + ": " + integration.Name + ")"
	}
	return strings.Join(lines, "; ")
}

// findIntegration returns the caller's integration with the given ID, name
// or kind. Without a ref it is the only one of the kinds a widget type
// takes; a type that takes none gets nil.
func (t *tools) findIntegration(ctx context.Context, userID, ref string, kinds []string) (*models.Integration, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" && len(kinds) == 0 {
		return nil, nil
	}
	integrations, err := t.deps.Integrations.List(ctx, userID)
	if err != nil {
		return nil, internalError("load integrations", err)
	}
	var matches []models.Integration
	if ref == "" {
		for _, integration := range integrations {
			if slices.Contains(kinds, integration.Kind) {
				matches = append(matches, integration)
			}
		}
		switch len(matches) {
		case 1:
			return &matches[0], nil
		case 0:
			return nil, fmt.Errorf("this widget reads through an integration of kind %s and there is none. The user adds it in Settings, Integrations: it takes a credential, which never goes through here", strings.Join(kinds, " or "))
		}
		return nil, fmt.Errorf("%d integrations fit this widget; say which in \"integration\": %s", len(matches), integrationLines(matches))
	}
	var named, kind []models.Integration
	for i := range integrations {
		switch {
		case integrations[i].ID == ref:
			return &integrations[i], nil
		case strings.EqualFold(strings.TrimSpace(integrations[i].Name), ref):
			named = append(named, integrations[i])
		case strings.EqualFold(integrations[i].Kind, ref):
			kind = append(kind, integrations[i])
		}
	}
	matches = named
	if len(matches) == 0 {
		matches = kind
	}
	switch len(matches) {
	case 1:
		return &matches[0], nil
	case 0:
		if len(integrations) == 0 {
			return nil, fmt.Errorf("no integration %q: there are none", ref)
		}
		return nil, fmt.Errorf("no integration %q; integrations: %s", ref, integrationLines(integrations))
	}
	return nil, fmt.Errorf("%d integrations match %q; use the ID: %s", len(matches), ref, integrationLines(matches))
}

func (t *tools) listWidgetTypes(_ context.Context, req *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, WidgetTypes, error) {
	if _, err := callerOf(req.Extra); err != nil {
		return nil, WidgetTypes{}, err
	}
	// As somebody who is not an admin: the types left are the ones these
	// tools can set up
	metas := t.deps.WidgetAdmin.Types(false)
	types := make([]WidgetTypeInfo, 0, len(metas))
	for _, meta := range metas {
		info := WidgetTypeInfo{
			Type:              meta.Type,
			Name:              meta.Name,
			Category:          meta.Category,
			DefaultSize:       meta.DefaultSize,
			Sizes:             meta.AllowedSizes,
			Integrations:      meta.IntegrationKinds,
			Static:            meta.Static,
			RefreshSeconds:    meta.DefaultRefreshSeconds,
			MinRefreshSeconds: meta.MinRefreshSeconds,
		}
		if widgetType, ok := widgettypes.Get(meta.Type); ok {
			// What the type makes of no settings at all is its defaults,
			// or the reason it needs some
			if config, err := widgetType.Validate(json.RawMessage(`{}`)); err != nil {
				info.ConfigNeeded = err.Error()
			} else {
				info.DefaultConfig = widgettypes.StripURLSecrets(decodeJSON(config))
			}
		}
		types = append(types, info)
	}
	return nil, WidgetTypes{Types: types}, nil
}

func (t *tools) addWidget(ctx context.Context, req *mcp.CallToolRequest, in addWidgetInput) (*mcp.CallToolResult, WidgetSaved, error) {
	who, err := t.widgetWriter(req)
	if err != nil {
		return nil, WidgetSaved{}, err
	}
	typ := strings.TrimSpace(in.Type)
	index := slices.IndexFunc(t.deps.WidgetAdmin.Types(false), func(meta widgettypes.Meta) bool { return meta.Type == typ })
	if index < 0 {
		return nil, WidgetSaved{}, fmt.Errorf("no widget type %q that can be added from here; see list_widget_types", typ)
	}
	meta := t.deps.WidgetAdmin.Types(false)[index]

	request := &models.WidgetRequest{Type: typ, RefreshSeconds: in.RefreshSeconds}
	if title := strings.TrimSpace(in.Title); title != "" {
		request.Title = &title
	}
	if size := strings.TrimSpace(in.Size); size != "" {
		request.CardSize = &size
	}
	integration, err := t.findIntegration(ctx, who.userID, in.Integration, meta.IntegrationKinds)
	if err != nil {
		return nil, WidgetSaved{}, err
	}
	if integration != nil {
		request.IntegrationID = &integration.ID
	}
	if strings.TrimSpace(in.Group) != "" {
		group, err := t.findGroup(ctx, who.userID, in.Group)
		if err != nil {
			return nil, WidgetSaved{}, err
		}
		request.GroupID = &group.ID
	}
	config := in.Config
	if config == nil {
		config = map[string]any{}
	}
	if request.Config, err = json.Marshal(config); err != nil {
		return nil, WidgetSaved{}, errors.New("the settings are not valid JSON")
	}

	widget, err := t.deps.WidgetAdmin.Create(ctx, who.userID, false, request)
	if err != nil {
		log.Printf("MCP write: user=%s add_widget type=%s -> refused", who.userID, typ)
		return nil, WidgetSaved{}, widgetError("add the widget", err)
	}
	log.Printf("MCP write: user=%s add_widget type=%s -> %s", who.userID, typ, widget.ID)
	return nil, widgetSaved(widget), nil
}

func (t *tools) updateWidget(ctx context.Context, req *mcp.CallToolRequest, in updateWidgetInput) (*mcp.CallToolResult, WidgetSaved, error) {
	who, err := t.widgetWriter(req)
	if err != nil {
		return nil, WidgetSaved{}, err
	}
	current, err := t.findWidget(ctx, who.userID, in.Widget)
	if err != nil {
		return nil, WidgetSaved{}, err
	}

	request := &models.WidgetRequest{RefreshSeconds: in.RefreshSeconds, Enabled: in.Enabled}
	if in.Title != nil {
		title := strings.TrimSpace(*in.Title)
		request.Title = &title
	}
	if size := strings.TrimSpace(in.Size); size != "" {
		request.CardSize = &size
	}
	if in.Integration != nil {
		// An empty text clears it, as in the API
		id := ""
		if strings.TrimSpace(*in.Integration) != "" {
			integration, err := t.findIntegration(ctx, who.userID, *in.Integration, nil)
			if err != nil {
				return nil, WidgetSaved{}, err
			}
			id = integration.ID
		}
		request.IntegrationID = &id
	}
	if in.Group != nil {
		id := ""
		if strings.TrimSpace(*in.Group) != "" {
			group, err := t.findGroup(ctx, who.userID, *in.Group)
			if err != nil {
				return nil, WidgetSaved{}, err
			}
			id = group.ID
		}
		request.GroupID = &id
	}
	if len(in.Config) > 0 {
		// The stored settings come with their secrets masked; a mask that
		// goes back unchanged keeps the stored value
		merged := map[string]any{}
		if len(current.Config) > 0 {
			if err := json.Unmarshal(current.Config, &merged); err != nil {
				return nil, WidgetSaved{}, internalError("read the settings of the widget", err)
			}
		}
		for key, value := range in.Config {
			merged[key] = value
		}
		if request.Config, err = json.Marshal(merged); err != nil {
			return nil, WidgetSaved{}, errors.New("the settings are not valid JSON")
		}
	}

	widget, err := t.deps.WidgetAdmin.Update(ctx, current.ID, who.userID, false, request)
	if err != nil {
		log.Printf("MCP write: user=%s update_widget %s -> refused", who.userID, current.ID)
		return nil, WidgetSaved{}, widgetError("change the widget", err)
	}
	log.Printf("MCP write: user=%s update_widget %s -> ok", who.userID, current.ID)
	return nil, widgetSaved(widget), nil
}

func (t *tools) refreshWidget(ctx context.Context, req *mcp.CallToolRequest, in widgetRefInput) (*mcp.CallToolResult, WidgetRefreshed, error) {
	who, err := t.widgetWriter(req)
	if err != nil {
		return nil, WidgetRefreshed{}, err
	}
	widget, err := t.findWidget(ctx, who.userID, in.Widget)
	if err != nil {
		return nil, WidgetRefreshed{}, err
	}
	if err := t.deps.WidgetAdmin.Refresh(ctx, widget.ID, who.userID); err != nil {
		return nil, WidgetRefreshed{}, widgetError("refresh the widget", err)
	}
	log.Printf("MCP write: user=%s refresh_widget %s -> ok", who.userID, widget.ID)
	return nil, WidgetRefreshed{ID: widget.ID, Type: widget.Type, Note: "It is reading now; get_widget_data has the new data in a few seconds."}, nil
}

func (t *tools) deleteWidget(ctx context.Context, req *mcp.CallToolRequest, in deleteWidgetInput) (*mcp.CallToolResult, Deleted, error) {
	who, err := t.widgetWriter(req)
	if err != nil {
		return nil, Deleted{}, err
	}
	widget, err := t.findWidget(ctx, who.userID, in.Widget)
	if err != nil {
		return nil, Deleted{}, err
	}
	name := widgetName(widget)
	if err := confirmed("widget", name, in.Confirm); err != nil {
		return nil, Deleted{}, err
	}
	if err := t.deps.WidgetAdmin.Delete(ctx, widget.ID, who.userID); err != nil {
		log.Printf("MCP write: user=%s delete_widget %s -> refused", who.userID, widget.ID)
		return nil, Deleted{}, widgetError("delete the widget", err)
	}
	log.Printf("MCP write: user=%s delete_widget %s -> ok", who.userID, widget.ID)
	return nil, Deleted{Deleted: name, ID: widget.ID}, nil
}
