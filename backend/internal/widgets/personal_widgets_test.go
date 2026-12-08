package widgets

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nimbus/backend/internal/integrations"
	"github.com/nimbus/backend/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFREDValidate(t *testing.T) {
	runConfigCases(t, "fred", []configCase{
		{"defaults", `{"series":[{"id":" dgs10 "}]}`, `{"series":[{"id":"DGS10","label":""}],"points":90}`, ""},
		{"full", `{"series":[{"id":"DGS10","label":" 10 years "},{"id":"VIXCLS","label":""}],"points":30,"extra":1}`,
			`{"series":[{"id":"DGS10","label":"10 years"},{"id":"VIXCLS","label":""}],"points":30}`, ""},
		{"no series", `{}`, "", "at least one series"},
		{"too many", `{"series":[{"id":"A"},{"id":"B"},{"id":"C"},{"id":"D"},{"id":"E"}]}`, "", "4 series at most"},
		{"bad id", `{"series":[{"id":"DGS 10"}]}`, "", "FRED series ID"},
		{"path in id", `{"series":[{"id":"../x"}]}`, "", "FRED series ID"},
		{"twice", `{"series":[{"id":"DGS10"},{"id":"dgs10"}]}`, "", "listed twice"},
		{"too few points", `{"series":[{"id":"DGS10"}],"points":5}`, "", "observations"},
		{"too many points", `{"series":[{"id":"DGS10"}],"points":1000}`, "", "observations"},
	})
}

func TestFREDFetch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		assert.Equal(t, "/fred/series/observations", r.URL.Path)
		assert.Equal(t, "key", query.Get("api_key"))
		assert.Equal(t, "30", query.Get("limit"))
		switch query.Get("series_id") {
		case "DGS10":
			fmt.Fprint(w, `{"observations":[{"date":"2026-12-04","value":"4.25"},{"date":"2026-12-03","value":"."},{"date":"2026-12-02","value":"4.18"},{"date":"2026-12-01","value":"4.10"}]}`)
		case "NODATA":
			fmt.Fprint(w, `{"observations":[]}`)
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(server.Close)
	conn := &integrations.Conn{BaseURL: server.URL, Creds: models.IntegrationCredentials{APIKey: "key"}, Client: http.DefaultClient, State: &integrations.State{}}
	w, _ := Get("fred")
	fetch := func(config string, conn *integrations.Conn) (any, error) {
		return w.(Fetcher).Fetch(context.Background(), &FetchRequest{Config: json.RawMessage(config), Client: http.DefaultClient, Integration: conn})
	}

	got, err := fetch(`{"series":[{"id":"DGS10","label":"10 years"},{"id":"NODATA","label":""},{"id":"MISSING","label":""}],"points":30}`, conn)
	require.NoError(t, err)
	encoded, err := json.Marshal(got)
	require.NoError(t, err)
	// Newest value first in the numbers, oldest first in the sparkline; a
	// series that fails or is empty does not take the others down
	assert.JSONEq(t, `{"series":[
		{"id":"DGS10","label":"10 years","value":4.25,"previous":4.18,"date":"2026-12-04","points":[4.10,4.18,4.25]},
		{"id":"NODATA","label":"NODATA","value":null,"previous":null,"date":"","points":[],"error":"no data"},
		{"id":"MISSING","label":"MISSING","value":null,"previous":null,"date":"","points":[],"error":"/fred/series/observations returned status 400"}
	]}`, string(encoded))

	// Every series failing is the widget's error
	_, err = fetch(`{"series":[{"id":"MISSING","label":""}],"points":30}`, conn)
	assert.ErrorContains(t, err, "status 400")

	_, err = fetch(`{"series":[{"id":"DGS10","label":""}],"points":30}`, nil)
	assert.ErrorContains(t, err, "no FRED integration")
}

func TestActionValidate(t *testing.T) {
	runConfigCases(t, "action", []configCase{
		{"minimal", `{"action":" run "}`, `{"action":"run","label":""}`, ""},
		{"with a label", `{"action":"use_b","label":" Gaming ","extra":true}`, `{"action":"use_b","label":"Gaming"}`, ""},
		{"no action", `{}`, "", "pick an action"},
		{"not a key", `{"action":"Run It"}`, "", "pick an action"},
		{"long label", `{"action":"run","label":"` + "0123456789012345678901234567890123456789x" + `"}`, "", "40 characters"},
	})
}

// The button's kinds are a literal list; it must match the kinds that have actions
func TestActionKindsMatchTheActors(t *testing.T) {
	assert.ElementsMatch(t, integrations.ActorKinds(), actionIntegrationKinds)
	w, _ := Get("action")
	assert.True(t, w.Meta().Static)
}

func TestClaudeUsageValidate(t *testing.T) {
	runConfigCases(t, "claude_usage", []configCase{
		{"defaults", `{}`, `{"days":30,"hide_keys":false,"hide_limits":false,"hide_code":false}`, ""},
		{"full", `{"days":7,"hide_keys":true,"hide_limits":true,"hide_code":true,"extra":1}`,
			`{"days":7,"hide_keys":true,"hide_limits":true,"hide_code":true}`, ""},
		{"too few days", `{"days":3}`, "", "7 to 31 days"},
		{"too many days", `{"days":90}`, "", "7 to 31 days"},
	})
	w, _ := Get("claude_usage")
	meta := w.Meta()
	// Cost closes once a day: that is the pace unless the user asks for more
	assert.Equal(t, 86400, meta.DefaultRefreshSeconds)
	assert.Equal(t, 3600, meta.MinRefreshSeconds)
	assert.Equal(t, []string{"anthropic"}, meta.IntegrationKinds)
}

func TestClaudeUsageFetch(t *testing.T) {
	// The requests of a report run side by side
	var (
		mu    sync.Mutex
		paths []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "admin", r.Header.Get("x-api-key"))
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/v1/organizations/me":
			fmt.Fprint(w, `{"id":"org-1","name":"Homelab"}`)
		case "/v1/organizations/usage_report/messages":
			assert.Equal(t, "2026-12-01T00:00:00Z", r.URL.Query().Get("starting_at"))
			assert.Equal(t, "2026-12-08T00:00:00Z", r.URL.Query().Get("ending_at"))
			fmt.Fprint(w, `{"data":[{"starting_at":"2026-12-07T00:00:00Z","results":[{"model":"claude-sonnet-5-5","uncached_input_tokens":10,"output_tokens":5}]}],"has_more":false}`)
		case "/v1/organizations/cost_report":
			fmt.Fprint(w, `{"data":[{"starting_at":"2026-12-07T00:00:00Z","results":[{"amount":"250","model":"claude-sonnet-5-5"}]}],"has_more":false}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	claudeNow = func() time.Time { return time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { claudeNow = time.Now })
	conn := &integrations.Conn{BaseURL: server.URL, Creds: models.IntegrationCredentials{APIKey: "admin"}, Client: http.DefaultClient, State: &integrations.State{}}
	w, _ := Get("claude_usage")
	fetch := func(config string, conn *integrations.Conn) (any, error) {
		return w.(Fetcher).Fetch(context.Background(), &FetchRequest{Config: json.RawMessage(config), Client: http.DefaultClient, Integration: conn})
	}

	// With the extras hidden only the report itself is asked for
	got, err := fetch(`{"days":7,"hide_keys":true,"hide_limits":true,"hide_code":true}`, conn)
	require.NoError(t, err)
	report := got.(*integrations.ClaudeReport)
	assert.Equal(t, "Homelab", report.Organization)
	assert.Equal(t, "2026-12-07", report.Until)
	assert.Len(t, report.Daily, 7)
	assert.InDelta(t, 2.5, report.Totals.Cost, 1e-9)
	assert.Equal(t, int64(15), report.Totals.Total())
	mu.Lock()
	assert.Len(t, paths, 3)
	mu.Unlock()

	_, err = fetch(`{"days":7}`, nil)
	assert.ErrorContains(t, err, "no Claude integration")
}

func TestRailwayValidate(t *testing.T) {
	runConfigCases(t, "railway", []configCase{
		{"defaults", `{}`, `{"hide_usage":false}`, ""},
		{"without usage", `{"hide_usage":true,"extra":1}`, `{"hide_usage":true}`, ""},
	})
	w, _ := Get("railway")
	meta := w.Meta()
	assert.Equal(t, []string{"railway"}, meta.IntegrationKinds)
	// Up to five requests a read; the smallest Railway plan allows a hundred an hour
	assert.Equal(t, 900, meta.DefaultRefreshSeconds)
	assert.Equal(t, 300, meta.MinRefreshSeconds)
}

func TestRailwayFetch(t *testing.T) {
	var (
		mu      sync.Mutex
		queries int
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/graphql/v2", r.URL.Path)
		assert.Equal(t, "Bearer token", r.Header.Get("Authorization"))
		var body struct {
			Query string `json:"query"`
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		mu.Lock()
		queries++
		mu.Unlock()
		switch {
		case strings.Contains(body.Query, "me {"):
			fmt.Fprint(w, `{"data":{"me":{"workspaces":[{"id":"ws"}]}}}`)
		case strings.Contains(body.Query, "serviceInstances"):
			fmt.Fprint(w, `{"data":{"workspace":{"name":"Home"},"projects":{"edges":[{"node":{"id":"p","name":"Web",
				"services":{"edges":[{"node":{"id":"s","name":"api"}}]},
				"environments":{"edges":[{"node":{"isEphemeral":false,"serviceInstances":{"edges":[
					{"node":{"serviceId":"s","latestDeployment":{"status":"SUCCESS","createdAt":"2026-12-07T08:00:00Z"}}}]}}}]}}}]}}}`)
		default:
			t.Errorf("unexpected query %s", body.Query)
		}
	}))
	t.Cleanup(server.Close)
	conn := &integrations.Conn{BaseURL: server.URL, Creds: models.IntegrationCredentials{Token: "token"}, Client: http.DefaultClient, State: &integrations.State{}}
	w, _ := Get("railway")
	fetch := func(config string, conn *integrations.Conn) (any, error) {
		return w.(Fetcher).Fetch(context.Background(), &FetchRequest{Config: json.RawMessage(config), Client: http.DefaultClient, Integration: conn})
	}

	// Without usage only the workspace and its projects are asked for
	got, err := fetch(`{"hide_usage":true}`, conn)
	require.NoError(t, err)
	report := got.(*integrations.RailwayReport)
	assert.Equal(t, "Home", report.Workspace)
	assert.Equal(t, 1, report.Services)
	assert.Equal(t, "success", report.Projects[0].Services[0].Status)
	assert.Nil(t, report.Usage)
	mu.Lock()
	assert.Equal(t, 2, queries)
	mu.Unlock()

	_, err = fetch(`{}`, nil)
	assert.ErrorContains(t, err, "no Railway integration")
}

func TestProxmoxValidate(t *testing.T) {
	runConfigCases(t, "proxmox", []configCase{
		{"defaults", `{}`, `{"hide_stopped":false,"hide_storage":false}`, ""},
		{"full", `{"hide_stopped":true,"hide_storage":true,"extra":1}`, `{"hide_stopped":true,"hide_storage":true}`, ""},
	})
	w, _ := Get("proxmox")
	assert.Equal(t, []string{"proxmox"}, w.Meta().IntegrationKinds)
}

func TestProxmoxFetch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "PVEAPIToken=nimbus@pve!ro=abc", r.Header.Get("Authorization"))
		switch r.URL.Path {
		case "/api2/json/version":
			fmt.Fprint(w, `{"data":{"version":"8.4.1"}}`)
		case "/api2/json/cluster/resources":
			fmt.Fprint(w, `{"data":[
				{"type":"node","node":"pve","status":"online","cpu":0.25,"maxcpu":8},
				{"type":"qemu","node":"pve","vmid":100,"name":"dev","status":"running"},
				{"type":"qemu","node":"pve","vmid":130,"name":"bazzite","status":"stopped"},
				{"type":"lxc","node":"pve","vmid":113,"name":"docker","status":"running"},
				{"type":"storage","node":"pve","storage":"local","status":"available","disk":1,"maxdisk":2}
			]}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	conn := &integrations.Conn{BaseURL: server.URL, Creds: models.IntegrationCredentials{Token: "nimbus@pve!ro=abc"}, Client: http.DefaultClient, State: &integrations.State{}}
	w, _ := Get("proxmox")
	fetch := func(config string, conn *integrations.Conn) (*integrations.ProxmoxReport, error) {
		got, err := w.(Fetcher).Fetch(context.Background(), &FetchRequest{Config: json.RawMessage(config), Client: http.DefaultClient, Integration: conn})
		if err != nil {
			return nil, err
		}
		return got.(*integrations.ProxmoxReport), nil
	}

	report, err := fetch(`{}`, conn)
	require.NoError(t, err)
	assert.Equal(t, "8.4.1", report.Version)
	assert.Len(t, report.Guests, 3)
	assert.Len(t, report.Storages, 1)

	// Hidden guests still count; hidden storage is an empty list, not a missing one
	report, err = fetch(`{"hide_stopped":true,"hide_storage":true}`, conn)
	require.NoError(t, err)
	assert.Len(t, report.Guests, 2)
	assert.Equal(t, integrations.ProxmoxCount{Running: 1, Total: 2}, report.VMs)
	assert.Equal(t, []integrations.ProxmoxStorage{}, report.Storages)

	_, err = fetch(`{}`, nil)
	assert.ErrorContains(t, err, "no Proxmox integration")
}

func TestTraktValidate(t *testing.T) {
	runConfigCases(t, "trakt", []configCase{
		{"defaults", `{}`, `{"limit":6,"hide_upcoming":false,"hide_history":false,"hide_watchlist":false,"hide_stats":false,"hide_trending":false,"hide_posters":false}`, ""},
		{"full", `{"limit":15,"hide_upcoming":true,"hide_history":true,"hide_watchlist":true,"hide_stats":true,"extra":1}`,
			`{"limit":15,"hide_upcoming":true,"hide_history":true,"hide_watchlist":true,"hide_stats":true,"hide_trending":false,"hide_posters":false}`, ""},
		{"too few rows", `{"limit":2}`, "", "3 to 15 rows"},
		{"too many rows", `{"limit":16}`, "", "3 to 15 rows"},
		{"nothing left", `{"hide_upcoming":true,"hide_history":true,"hide_watchlist":true,"hide_stats":true,"hide_trending":true}`, "", "everything is hidden"},
	})
	w, _ := Get("trakt")
	meta := w.Meta()
	assert.Equal(t, []string{"trakt"}, meta.IntegrationKinds)
	// The first read is a request a show
	assert.Equal(t, 3600, meta.DefaultRefreshSeconds)
	assert.Equal(t, 900, meta.MinRefreshSeconds)
}

func TestTraktFetch(t *testing.T) {
	var (
		mu    sync.Mutex
		paths []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "client", r.Header.Get("trakt-api-key"))
		assert.Equal(t, "2", r.Header.Get("trakt-api-version"))
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/users/isma":
			fmt.Fprint(w, `{"username":"isma","private":false,"ids":{"slug":"isma"}}`)
		case "/users/isma/watched/shows":
			fmt.Fprint(w, `[{"last_watched_at":"2026-12-01T20:00:00.000Z","show":{"title":"Severance","year":2022,"ids":{"trakt":1,"slug":"severance"}}}]`)
		case "/shows/1/next_episode":
			fmt.Fprint(w, `{"season":3,"number":1,"first_aired":"2026-12-10T02:00:00.000Z"}`)
		case "/users/isma/history":
			assert.Equal(t, "page=1&limit=3", r.URL.RawQuery)
			fmt.Fprint(w, `[{"watched_at":"2026-12-07T21:30:00.000Z","type":"movie","movie":{"title":"Dune","year":2021,"ids":{"trakt":7,"slug":"dune-2021"}}}]`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	traktNow = func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { traktNow = time.Now })
	conn := &integrations.Conn{
		BaseURL: server.URL, Creds: models.IntegrationCredentials{APIKey: "client"}, Options: json.RawMessage(`{"username":"isma"}`),
		Client: http.DefaultClient, State: &integrations.State{},
	}
	w, _ := Get("trakt")
	fetch := func(config string, conn *integrations.Conn) (any, error) {
		return w.(Fetcher).Fetch(context.Background(), &FetchRequest{Config: json.RawMessage(config), Client: http.DefaultClient, Integration: conn})
	}

	// A hidden part is not asked for: no watchlist, statistics, trends or
	// posters here
	got, err := fetch(`{"limit":3,"hide_watchlist":true,"hide_stats":true,"hide_trending":true,"hide_posters":true}`, conn)
	require.NoError(t, err)
	report := got.(*integrations.TraktReport)
	assert.Equal(t, "isma", report.User)
	require.Len(t, report.Upcoming, 1)
	assert.Equal(t, "2026-12-10T02:00:00Z", report.Upcoming[0].AirsAt)
	require.Len(t, report.History, 1)
	assert.Equal(t, "Dune", report.History[0].Title)
	assert.Nil(t, report.Watchlist)
	assert.Nil(t, report.Stats)
	assert.Nil(t, report.Trending)
	mu.Lock()
	assert.Len(t, paths, 4)
	mu.Unlock()

	_, err = fetch(`{}`, nil)
	assert.ErrorContains(t, err, "no Trakt integration")
}
