package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/nimbus/backend/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRailway answers the queries of a workspace report like the public
// GraphQL API. refuse makes one kind of query fail with Railway's words.
type fakeRailway struct {
	mu     sync.Mutex
	asked  map[string]int
	vars   map[string]map[string]any
	refuse map[string]string
}

const fakeRailwayWorkspace = "aaaaaaaa-1111-2222-3333-444444444444"

func newFakeRailway(t *testing.T) (*fakeRailway, *Conn) {
	t.Helper()
	fake := &fakeRailway{asked: map[string]int{}, vars: map[string]map[string]any{}, refuse: map[string]string{}}
	answers := map[string]string{
		"me": `{"me":{"workspaces":[{"id":"` + fakeRailwayWorkspace + `"},{"id":"another"}]}}`,
		"projects": `{"workspace":{"name":"ismatron's Projects"},"projects":{"edges":[
			{"node":{"id":"p-fed","name":"Fed_Web",
			 "services":{"edges":[{"node":{"id":"s-web","name":"web"}},{"node":{"id":"s-idle","name":"idle"}},{"node":{"id":"s-cron","name":"cron"}}]},
			 "environments":{"edges":[{"node":{"isEphemeral":false,"serviceInstances":{"edges":[
				{"node":{"serviceId":"s-web","latestDeployment":{"status":"CRASHED","createdAt":"2026-12-07T08:00:00.000Z"}}},
				{"node":{"serviceId":"s-idle","latestDeployment":{"status":"SLEEPING","createdAt":"2026-10-01T09:00:00.000Z"}}},
				{"node":{"serviceId":"s-cron","latestDeployment":null}}]}}}]}}},
			{"node":{"id":"p-n8n","name":"N8N_Proyect",
			 "services":{"edges":[{"node":{"id":"s-pg","name":"Postgres"}},{"node":{"id":"s-n8n","name":"n8n"}}]},
			 "environments":{"edges":[
				{"node":{"isEphemeral":false,"serviceInstances":{"edges":[
					{"node":{"serviceId":"s-n8n","latestDeployment":{"status":"SUCCESS","createdAt":"2026-12-05T10:00:00.000Z"}}},
					{"node":{"serviceId":"s-pg","latestDeployment":{"status":"SUCCESS","createdAt":"2026-11-01T12:00:00.000Z"}}}]}}},
				{"node":{"isEphemeral":true,"serviceInstances":{"edges":[
					{"node":{"serviceId":"s-n8n","latestDeployment":{"status":"FAILED","createdAt":"2026-12-08T10:00:00.000Z"}}}]}}}]}}}
		]}}`,
		"customer": `{"workspace":{"customer":{"currentUsage":6.5,
			"billingPeriod":{"start":"2026-11-20T00:00:00.000Z","end":"2026-12-20T00:00:00.000Z"},
			"usageLimit":{"softLimit":10,"hardLimit":null,"isOverLimit":false}}}}`,
		"spend": `{"workspace":{"customer":{"currentUsage":6.5}}}`,
		// 2160 vCPU-minutes, 4320 GB-minutes of memory, 20 GB out and 288000
		// GB-minutes of volume are a dollar each
		"usage": `{"usage":[
			{"measurement":"CPU_USAGE","value":2160,"tags":{"projectId":"p-n8n","serviceId":"s-n8n"}},
			{"measurement":"MEMORY_USAGE_GB","value":8640,"tags":{"projectId":"p-n8n","serviceId":"s-n8n"}},
			{"measurement":"MEMORY_USAGE_GB","value":4320,"tags":{"projectId":"p-n8n","serviceId":"s-pg"}},
			{"measurement":"DISK_USAGE_GB","value":288000,"tags":{"projectId":"p-n8n","serviceId":"s-pg"}},
			{"measurement":"NETWORK_TX_GB","value":10,"tags":{"projectId":"p-fed","serviceId":"s-web"}},
			{"measurement":"CPU_USAGE","value":1080,"tags":{"projectId":"p-gone","serviceId":"s-gone"}},
			{"measurement":"CPU_LIMIT","value":999999,"tags":{"projectId":"p-fed","serviceId":"s-web"}}
		]}`,
		"estimate": `{"estimatedUsage":[
			{"measurement":"CPU_USAGE","estimatedValue":4320},
			{"measurement":"MEMORY_USAGE_GB","estimatedValue":25920},
			{"measurement":"NETWORK_TX_GB","estimatedValue":20}
		]}`,
	}
	server := fakeApp(t, map[string]http.HandlerFunc{
		"POST /graphql/v2": func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Query     string         `json:"query"`
				Variables map[string]any `json:"variables"`
			}
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.NotContains(t, body.Query, "mutation", "the integration only reads")
			kind := ""
			switch {
			case strings.Contains(body.Query, "me {"):
				kind = "me"
			case strings.Contains(body.Query, "serviceInstances"):
				kind = "projects"
			case strings.Contains(body.Query, "billingPeriod"):
				kind = "customer"
			case strings.Contains(body.Query, "currentUsage"):
				kind = "spend"
			case strings.Contains(body.Query, "estimatedUsage("):
				kind = "estimate"
			case strings.Contains(body.Query, "usage("):
				kind = "usage"
			default:
				t.Errorf("unexpected query %s", body.Query)
			}
			fake.mu.Lock()
			fake.asked[kind]++
			fake.vars[kind] = body.Variables
			refusal := fake.refuse[kind]
			fake.mu.Unlock()
			switch {
			case r.Header.Get("Authorization") != "Bearer token":
				fmt.Fprint(w, `{"errors":[{"message":"Not Authorized"}],"data":null}`)
			case refusal != "":
				fmt.Fprintf(w, `{"errors":[{"message":%q}],"data":null}`, refusal)
			default:
				fmt.Fprintf(w, `{"data":%s}`, answers[kind])
			}
		},
	})
	return fake, newTestConn(server.URL, models.IntegrationCredentials{Token: "token"})
}

func (f *fakeRailway) count(kind string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked[kind]
}

func TestRailwayOverview(t *testing.T) {
	fake, conn := newFakeRailway(t)
	ctx := context.Background()
	report, err := RailwayOverview(ctx, conn, RailwayQuery{Usage: true})
	require.NoError(t, err)
	encoded, err := json.Marshal(report)
	require.NoError(t, err)
	// Projects and services the dearest first; a preview environment's failed
	// deployment does not count; the project that is gone is a line of its own
	assert.JSONEq(t, `{
		"workspace":"ismatron's Projects",
		"projects":[
			{"name":"N8N_Proyect","cost":5,"services":[
				{"name":"n8n","status":"success","deployed_at":"2026-12-05T10:00:00Z","cost":3},
				{"name":"Postgres","status":"success","deployed_at":"2026-11-01T12:00:00Z","cost":2}]},
			{"name":"Fed_Web","cost":0.5,"services":[
				{"name":"web","status":"crashed","deployed_at":"2026-12-07T08:00:00Z","cost":0.5},
				{"name":"cron","status":"","cost":0},
				{"name":"idle","status":"sleeping","deployed_at":"2026-10-01T09:00:00Z","cost":0}]},
			{"name":"","cost":0.5,"deleted":true,"services":[]}
		],
		"services":5,"failed":1,"last_deploy":"2026-12-07T08:00:00Z",
		"usage":{"start":"2026-11-20T00:00:00.000Z","end":"2026-12-20T00:00:00.000Z",
			"current":6.5,"estimated":9.5,"soft_limit":10,"hard_limit":null,"over_limit":false,
			"breakdown":{"cpu":1.5,"memory":3,"egress":0.5,"volume":1,"backup":0}}
	}`, string(encoded))

	// The usage is asked for the billing period, of the workspace found
	fake.mu.Lock()
	usageVars := fake.vars["usage"]
	fake.mu.Unlock()
	assert.Equal(t, fakeRailwayWorkspace, usageVars["workspaceId"])
	assert.Equal(t, "2026-11-20T00:00:00.000Z", usageVars["startDate"])
	assert.Equal(t, "2026-12-20T00:00:00.000Z", usageVars["endDate"])

	// The workspace is asked once and remembered
	_, err = RailwayOverview(ctx, conn, RailwayQuery{})
	require.NoError(t, err)
	assert.Equal(t, 1, fake.count("me"))
	assert.Equal(t, 2, fake.count("projects"))
	// Without usage none of its three requests is made
	assert.Equal(t, 1, fake.count("customer"))
	assert.Equal(t, 1, fake.count("usage"))
	assert.Equal(t, 1, fake.count("estimate"))
}

func TestRailwayOverview_UsageIsOptional(t *testing.T) {
	fake, conn := newFakeRailway(t)
	ctx := context.Background()

	// A token that may not read billing: the projects stand, without cost
	fake.refuse["customer"] = "Not Authorized"
	report, err := RailwayOverview(ctx, conn, RailwayQuery{Usage: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"usage"}, report.Unread)
	assert.Nil(t, report.Usage)
	assert.Len(t, report.Projects, 2)
	assert.Equal(t, 5, report.Services)
	assert.Zero(t, report.Projects[0].Cost)
	// By name when nothing costs
	assert.Equal(t, "Fed_Web", report.Projects[0].Name)

	// No forecast: the rest of the usage stands
	delete(fake.refuse, "customer")
	fake.refuse["estimate"] = "Problem processing request"
	report, err = RailwayOverview(ctx, conn, RailwayQuery{Usage: true})
	require.NoError(t, err)
	assert.Empty(t, report.Unread)
	require.NotNil(t, report.Usage)
	assert.Nil(t, report.Usage.Estimated)
	assert.InDelta(t, 6.5, report.Usage.Current, 1e-9)

	// The projects are the report
	fake.refuse["projects"] = "Problem processing request"
	_, err = RailwayOverview(ctx, conn, RailwayQuery{Usage: true})
	assert.EqualError(t, err, "/graphql/v2 answered: Problem processing request")
}

func TestRailwayOverview_Workspace(t *testing.T) {
	fake, conn := newFakeRailway(t)
	ctx := context.Background()

	// A workspace token is valid and can't ask who it is
	fake.refuse["me"] = "Not Authorized"
	_, err := RailwayOverview(ctx, conn, RailwayQuery{})
	assert.ErrorIs(t, err, errRejected)
	assert.ErrorContains(t, err, "set the Workspace ID option")

	// With the option nobody asks
	conn.Options = json.RawMessage(`{"workspace":"bbbbbbbb-1111-2222-3333-444444444444"}`)
	_, err = RailwayOverview(ctx, conn, RailwayQuery{})
	require.NoError(t, err)
	assert.Equal(t, 1, fake.count("me"))
	fake.mu.Lock()
	assert.Equal(t, "bbbbbbbb-1111-2222-3333-444444444444", fake.vars["projects"]["workspaceId"])
	fake.mu.Unlock()

	// A token Railway does not know is rejected at the first question
	wrong := newTestConn(conn.BaseURL, models.IntegrationCredentials{Token: "wrong"})
	_, err = RailwayOverview(ctx, wrong, RailwayQuery{})
	assert.ErrorIs(t, err, errRejected)
}

func TestRailway_WholeWorkspace(t *testing.T) {
	impl := registered(t, "railway")
	meta := impl.Meta()
	assert.Equal(t, 900, meta.DefaultRefreshSeconds)
	assert.Equal(t, 300, meta.MinRefreshSeconds)
	for _, option := range meta.Options {
		assert.False(t, option.Required, option.Key)
	}

	fake, conn := newFakeRailway(t)
	ctx := context.Background()
	require.NoError(t, impl.Test(ctx, conn))

	// Without a project the figures are the workspace's, with what it spent
	payload, err := impl.Fetch(ctx, conn)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"services": 5, "failed": 1, "deployed": "7 Dec 08:00 UTC", "spend": 6.5}, payload.KPIs)
	assert.Equal(t, 1, fake.count("spend"))
	assert.Zero(t, fake.count("usage"))

	// A token without billing still gives the rest
	fake.refuse["spend"] = "Not Authorized"
	payload, err = impl.Fetch(ctx, conn)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"services": 5, "failed": 1, "deployed": "7 Dec 08:00 UTC", "spend": "-"}, payload.KPIs)

	// The widget of an integration with a project shows that project alone
	conn.Options = json.RawMessage(`{"project":"p-fed"}`)
	report, err := RailwayOverview(ctx, conn, RailwayQuery{Usage: true})
	require.NoError(t, err)
	require.Len(t, report.Projects, 1)
	assert.Equal(t, "Fed_Web", report.Projects[0].Name)
	assert.Equal(t, 3, report.Services)
}

// Railway answers 0 for a limit nobody set; that is no limit, not a limit of nothing
func TestRailwayLimit(t *testing.T) {
	zero, ten := 0.0, 10.0
	assert.Nil(t, railwayLimit(nil))
	assert.Nil(t, railwayLimit(&zero))
	assert.Equal(t, &ten, railwayLimit(&ten))
}

func TestRailwayCost(t *testing.T) {
	var cost RailwayCost
	// A vCPU and a GB of memory for a month, at Railway's list prices
	cost.add("CPU_USAGE", railwayMinutesInMonth)
	cost.add("MEMORY_USAGE_GB", railwayMinutesInMonth)
	cost.add("NETWORK_TX_GB", 100)
	cost.add("DISK_USAGE_GB", railwayMinutesInMonth)
	cost.add("BACKUP_USAGE_GB", railwayMinutesInMonth)
	cost.add("NETWORK_RX_GB", 1000) // not billed
	assert.Equal(t, RailwayCost{CPU: 20, Memory: 10, Egress: 5, Volume: 0.15, Backup: 0.15}, cost.rounded())
	assert.InDelta(t, 35.3, cost.total(), 1e-9)
}
