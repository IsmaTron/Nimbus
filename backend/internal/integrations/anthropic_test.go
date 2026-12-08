package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/nimbus/backend/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeAnthropic answers like the Admin API for a report that ends on
// 2026-12-08. Routes can be swapped to make one fail.
type fakeAnthropic struct {
	mu     sync.Mutex
	routes map[string]http.HandlerFunc
	seen   map[string][]string // raw queries by path
}

func newFakeAnthropic(t *testing.T) (*fakeAnthropic, *Conn) {
	t.Helper()
	fake := &fakeAnthropic{seen: map[string][]string{}}
	guard := func(handler http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("x-api-key") != "sk-ant-admin-test" {
				w.WriteHeader(http.StatusUnauthorized)
				fmt.Fprint(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
				return
			}
			assert.Equal(t, anthropicVersion, r.Header.Get("anthropic-version"))
			fake.mu.Lock()
			fake.seen[r.URL.Path] = append(fake.seen[r.URL.Path], r.URL.RawQuery)
			fake.mu.Unlock()
			handler(w, r)
		}
	}
	fake.routes = map[string]http.HandlerFunc{
		"GET /v1/organizations/me": func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"type":"organization","id":"org-1","name":"Homelab"}`)
		},
		"GET /v1/organizations/usage_report/messages": func(w http.ResponseWriter, r *http.Request) {
			query := r.URL.Query()
			assert.Equal(t, "1d", query.Get("bucket_width"))
			// Two pages, to check the cursor is followed
			if query.Get("page") == "" {
				fmt.Fprint(w, `{"data":[{"starting_at":"2026-12-06T00:00:00Z","ending_at":"2026-12-07T00:00:00Z","results":[
					{"api_key_id":"apikey_n8n","model":"claude-sonnet-5-5","uncached_input_tokens":1000,"cache_read_input_tokens":4000,
					 "cache_creation":{"ephemeral_1h_input_tokens":100,"ephemeral_5m_input_tokens":400},"output_tokens":500,
					 "server_tool_use":{"web_search_requests":3}},
					{"api_key_id":null,"model":"claude-haiku-5-5","uncached_input_tokens":200,"cache_read_input_tokens":0,
					 "cache_creation":{"ephemeral_1h_input_tokens":0,"ephemeral_5m_input_tokens":0},"output_tokens":50,
					 "server_tool_use":{"web_search_requests":0}}
				]}],"has_more":true,"next_page":"page_2"}`)
				return
			}
			assert.Equal(t, "page_2", query.Get("page"))
			fmt.Fprint(w, `{"data":[{"starting_at":"2026-12-07T00:00:00Z","ending_at":"2026-12-08T00:00:00Z","results":[
				{"api_key_id":"apikey_n8n","model":"claude-sonnet-5-5","uncached_input_tokens":2000,"cache_read_input_tokens":0,
				 "cache_creation":{"ephemeral_1h_input_tokens":0,"ephemeral_5m_input_tokens":0},"output_tokens":1000,
				 "server_tool_use":{"web_search_requests":1}},
				{"api_key_id":"apikey_gone","model":"claude-opus-5-5","uncached_input_tokens":300,"cache_read_input_tokens":0,
				 "cache_creation":{"ephemeral_1h_input_tokens":0,"ephemeral_5m_input_tokens":0},"output_tokens":700,
				 "server_tool_use":{"web_search_requests":0}}
			]}],"has_more":false,"next_page":null}`)
		},
		"GET /v1/organizations/cost_report": func(w http.ResponseWriter, r *http.Request) {
			// Amounts are cents
			fmt.Fprint(w, `{"data":[
				{"starting_at":"2026-12-06T00:00:00Z","ending_at":"2026-12-07T00:00:00Z","results":[
					{"currency":"USD","amount":"150.5","model":"claude-sonnet-5-5","cost_type":"tokens","description":"Claude Sonnet 5.5 Usage - Input Tokens"},
					{"currency":"USD","amount":"3","model":null,"cost_type":"web_search","description":"Web Search Usage"}]},
				{"starting_at":"2026-12-07T00:00:00Z","ending_at":"2026-12-08T00:00:00Z","results":[
					{"currency":"USD","amount":"200","model":"claude-sonnet-5-5","cost_type":"tokens","description":"Claude Sonnet 5.5 Usage - Output Tokens"},
					{"currency":"USD","amount":"425.25","model":"claude-opus-5-5","cost_type":"tokens","description":"Claude Opus 5.5 Usage - Output Tokens"}]}
			],"has_more":false,"next_page":null}`)
		},
		"GET /v1/organizations/api_keys": func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"data":[
				{"id":"apikey_n8n","type":"api_key","name":"n8n","status":"active","partial_key_hint":"sk-ant-api03-R2D...igAA"},
				{"id":"apikey_idle","type":"api_key","name":"Pruebas","status":"active","partial_key_hint":"sk-ant-api03-abc...wxyz"},
				{"id":"apikey_old","type":"api_key","name":"Antigua","status":"archived","partial_key_hint":null}
			],"has_more":false,"first_id":"apikey_n8n","last_id":"apikey_old"}`)
		},
		"GET /v1/organizations/rate_limits": func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"data":[
				{"type":"rate_limit","id":"rl_1","group":{"type":"batch","id":"g1"},"models":null,
				 "limits":[{"type":"requests_per_minute","value":50}]},
				{"type":"rate_limit","id":"rl_2","group":{"type":"model_group","id":"g2","display_name":"Claude Sonnet 5.x"},
				 "models":["claude-sonnet-5-5"],
				 "limits":[{"type":"requests_per_minute","value":4000},{"type":"input_tokens_per_minute","value":2000000},{"type":"output_tokens_per_minute","value":400000}]}
			],"next_page":null}`)
		},
		"GET /v1/organizations/usage_report/claude_code": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("starting_at") != "2026-12-07" {
				fmt.Fprint(w, `{"data":[],"has_more":false,"next_page":null}`)
				return
			}
			fmt.Fprint(w, `{"data":[
				{"date":"2026-12-07T00:00:00Z","actor":{"type":"api_actor","api_key_name":"n8n"},
				 "core_metrics":{"num_sessions":2,"lines_of_code":{"added":120,"removed":30},"commits_by_claude_code":3,"pull_requests_by_claude_code":1},
				 "model_breakdown":[{"model":"claude-sonnet-5-5","estimated_cost":{"currency":"USD","amount":113}}]},
				{"date":"2026-12-07T00:00:00Z","actor":{"type":"user_actor","email_address":"someone@example.com"},
				 "core_metrics":{"num_sessions":1,"lines_of_code":{"added":5,"removed":0},"commits_by_claude_code":0,"pull_requests_by_claude_code":0},
				 "model_breakdown":[{"model":"claude-haiku-5-5","estimated_cost":{"currency":"USD","amount":7}}]}
			],"has_more":false,"next_page":null}`)
		},
	}
	routes := map[string]http.HandlerFunc{}
	for route := range fake.routes {
		routes[route] = guard(func(w http.ResponseWriter, r *http.Request) {
			fake.mu.Lock()
			handler := fake.routes[r.Method+" "+r.URL.Path]
			fake.mu.Unlock()
			handler(w, r)
		})
	}
	server := fakeApp(t, routes)
	return fake, newTestConn(server.URL, models.IntegrationCredentials{APIKey: "sk-ant-admin-test"})
}

func (f *fakeAnthropic) fail(route string, status int) { f.failWith(route, status, "") }

func (f *fakeAnthropic) failWith(route string, status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[route] = func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}
}

var anthropicTestNow = time.Date(2026, 12, 8, 10, 30, 0, 0, time.UTC)

func TestAnthropic(t *testing.T) {
	impl := registered(t, "anthropic")
	meta := impl.Meta()
	assert.True(t, meta.ReadOnly, "an admin key must never be used to change anything")
	assert.Equal(t, 86400, meta.DefaultRefreshSeconds)
	assert.Equal(t, 3600, meta.MinRefreshSeconds)

	_, conn := newFakeAnthropic(t)
	ctx := context.Background()
	require.NoError(t, impl.Test(ctx, conn))

	payload, err := impl.Fetch(ctx, conn)
	require.NoError(t, err)
	// Fetch reports up to today, which the fake has no data for; the test of
	// ClaudeUsage below pins the day
	assert.Contains(t, payload.KPIs, "spend")
	assert.Contains(t, payload.KPIs, "yesterday")
	assert.Contains(t, payload.KPIs, "tokens")

	// A refusal says where, what Anthropic answered, and that a key of
	// another kind is the likely cause; never the key
	wrong := newTestConn(conn.BaseURL, models.IntegrationCredentials{APIKey: "sk-ant-api03-not-admin"})
	err = impl.Test(ctx, wrong)
	assert.ErrorIs(t, err, errRejected)
	assert.EqualError(t, err, "the credentials were rejected: /v1/organizations/me returned status 401 (authentication_error: invalid x-api-key). "+
		"The reports need an Admin API key, which starts with sk-ant-admin; this looks like another kind of key")
	_, err = impl.Fetch(ctx, wrong)
	assert.ErrorIs(t, err, errRejected)
	assert.NotContains(t, err.Error(), "sk-ant-api03")
	assertUnreachable(t, impl, "/v1/organizations/me")
}

// A key can be let into the organization and refused the reports: the test
// of the connection must fail then, not only the widget afterwards
func TestAnthropic_TestReadsTheReports(t *testing.T) {
	impl := registered(t, "anthropic")
	fake, conn := newFakeAnthropic(t)
	ctx := context.Background()
	require.NoError(t, impl.Test(ctx, conn))
	fake.mu.Lock()
	usage := fake.seen["/v1/organizations/usage_report/messages"]
	cost := fake.seen["/v1/organizations/cost_report"]
	fake.mu.Unlock()
	// One day of each, the smallest question there is
	require.Len(t, usage, 1)
	require.Len(t, cost, 1)
	assert.Contains(t, usage[0], "limit=1")
	assert.NotContains(t, usage[0], "group_by")

	fake.failWith("GET /v1/organizations/cost_report", http.StatusForbidden,
		`{"type":"error","error":{"type":"permission_error","message":"This key cannot read cost reports."}}`)
	err := impl.Test(ctx, conn)
	assert.ErrorIs(t, err, errRejected)
	// An admin key gets no hint about the kind of key
	assert.EqualError(t, err, "the credentials were rejected: /v1/organizations/cost_report returned status 403 (permission_error: This key cannot read cost reports.)")

	fake.failWith("GET /v1/organizations/usage_report/messages", http.StatusBadRequest,
		`{"type":"error","error":{"type":"invalid_request_error","message":"starting_at is required"}}`)
	assert.EqualError(t, impl.Test(ctx, conn), "/v1/organizations/usage_report/messages returned status 400 (invalid_request_error: starting_at is required)")

	// An answer that is not Anthropic's error shape adds nothing
	fake.failWith("GET /v1/organizations/usage_report/messages", http.StatusBadGateway, "<html>bad gateway</html>")
	assert.EqualError(t, impl.Test(ctx, conn), "/v1/organizations/usage_report/messages returned status 502")
}

func TestClaudeUsage(t *testing.T) {
	fake, conn := newFakeAnthropic(t)
	report, err := ClaudeUsage(context.Background(), conn, ClaudeQuery{Days: 7, Now: anthropicTestNow, Keys: true, Limits: true, Code: true})
	require.NoError(t, err)
	encoded, err := json.Marshal(report)
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"organization":"Homelab","days":7,"until":"2026-12-07",
		"daily":[
			{"date":"2026-12-01","cost":0,"input":0,"output":0,"cache_read":0,"cache_write":0},
			{"date":"2026-12-02","cost":0,"input":0,"output":0,"cache_read":0,"cache_write":0},
			{"date":"2026-12-03","cost":0,"input":0,"output":0,"cache_read":0,"cache_write":0},
			{"date":"2026-12-04","cost":0,"input":0,"output":0,"cache_read":0,"cache_write":0},
			{"date":"2026-12-05","cost":0,"input":0,"output":0,"cache_read":0,"cache_write":0},
			{"date":"2026-12-06","cost":1.535,"input":1200,"output":550,"cache_read":4000,"cache_write":500},
			{"date":"2026-12-07","cost":6.2525,"input":2300,"output":1700,"cache_read":0,"cache_write":0}
		],
		"totals":{"cost":7.7875,"other_cost":0.03,"web_searches":4,"input":3500,"output":2250,"cache_read":4000,"cache_write":500},
		"models":[
			{"model":"claude-opus-5-5","cost":4.2525,"input":300,"output":700,"cache_read":0,"cache_write":0},
			{"model":"claude-sonnet-5-5","cost":3.505,"input":3000,"output":1500,"cache_read":4000,"cache_write":500},
			{"model":"claude-haiku-5-5","cost":0,"input":200,"output":50,"cache_read":0,"cache_write":0}
		],
		"keys":[
			{"name":"n8n","status":"active","tokens":9000},
			{"name":"","status":"deleted","tokens":1000},
			{"name":"","tokens":250,"console":true},
			{"name":"Pruebas","status":"active","tokens":0}
		],
		"limits":[
			{"name":"Claude Sonnet 5.x","kind":"model_group","models":["claude-sonnet-5-5"],"limits":{"requests_per_minute":4000,"input_tokens_per_minute":2000000,"output_tokens_per_minute":400000}},
			{"name":"batch","kind":"batch","limits":{"requests_per_minute":50}}
		],
		"code":{"days":7,"sessions":3,"lines_added":125,"lines_removed":30,"commits":3,"pull_requests":1,"cost":1.2}
	}`, string(encoded))
	// Neither a key nor the hint of one ever leaves the server
	assert.NotContains(t, string(encoded), "sk-ant")

	// The report ends at the last midnight UTC and asks a day of Claude Code at a time
	fake.mu.Lock()
	usageQuery := fake.seen["/v1/organizations/usage_report/messages"][0]
	costQuery := fake.seen["/v1/organizations/cost_report"][0]
	codeRequests := len(fake.seen["/v1/organizations/usage_report/claude_code"])
	fake.mu.Unlock()
	assert.Contains(t, usageQuery, "limit=31")
	assert.Contains(t, usageQuery, "group_by%5B%5D=model&group_by%5B%5D=api_key_id")
	assert.Contains(t, costQuery, "group_by%5B%5D=description")
	assert.Contains(t, usageQuery, "starting_at=2026-12-01T00%3A00%3A00Z")
	assert.Contains(t, usageQuery, "ending_at=2026-12-08T00%3A00%3A00Z")
	assert.Equal(t, 7, codeRequests)
}

func TestClaudeUsage_ExtrasAreOptional(t *testing.T) {
	fake, conn := newFakeAnthropic(t)
	ctx := context.Background()

	// Not asked for: not requested either
	report, err := ClaudeUsage(ctx, conn, ClaudeQuery{Days: 7, Now: anthropicTestNow})
	require.NoError(t, err)
	assert.Nil(t, report.Keys)
	assert.Nil(t, report.Limits)
	assert.Nil(t, report.Code)
	assert.Empty(t, report.Failed)
	fake.mu.Lock()
	assert.Empty(t, fake.seen["/v1/organizations/api_keys"])
	assert.Empty(t, fake.seen["/v1/organizations/rate_limits"])
	assert.Empty(t, fake.seen["/v1/organizations/usage_report/claude_code"])
	assert.NotContains(t, fake.seen["/v1/organizations/usage_report/messages"][0], "api_key_id")
	fake.mu.Unlock()

	// An extra that fails is named; the report stands
	fake.fail("GET /v1/organizations/rate_limits", http.StatusNotFound)
	fake.fail("GET /v1/organizations/usage_report/claude_code", http.StatusInternalServerError)
	fake.fail("GET /v1/organizations/me", http.StatusBadGateway)
	report, err = ClaudeUsage(ctx, conn, ClaudeQuery{Days: 7, Now: anthropicTestNow, Keys: true, Limits: true, Code: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"limits", "code"}, report.Failed)
	assert.Nil(t, report.Limits)
	assert.Nil(t, report.Code)
	assert.Len(t, report.Keys, 4)
	assert.Empty(t, report.Organization)
	assert.InDelta(t, 7.7875, report.Totals.Cost, 1e-9)

	// Nobody used Claude Code: no section, and no failure
	fake.mu.Lock()
	fake.routes["GET /v1/organizations/usage_report/claude_code"] = func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[],"has_more":false,"next_page":null}`)
	}
	fake.mu.Unlock()
	report, err = ClaudeUsage(ctx, conn, ClaudeQuery{Days: 7, Now: anthropicTestNow, Code: true})
	require.NoError(t, err)
	assert.Nil(t, report.Code)
	assert.Empty(t, report.Failed)
}

func TestClaudeUsage_Errors(t *testing.T) {
	fake, conn := newFakeAnthropic(t)
	ctx := context.Background()

	_, err := ClaudeUsage(ctx, conn, ClaudeQuery{Days: 32, Now: anthropicTestNow})
	assert.ErrorContains(t, err, "1 to 31 days")
	_, err = ClaudeUsage(ctx, conn, ClaudeQuery{Days: -1, Now: anthropicTestNow})
	assert.ErrorContains(t, err, "1 to 31 days")

	// Usage and cost are the report: without either there is none
	fake.fail("GET /v1/organizations/cost_report", http.StatusInternalServerError)
	_, err = ClaudeUsage(ctx, conn, ClaudeQuery{Days: 7, Now: anthropicTestNow})
	assert.EqualError(t, err, "/v1/organizations/cost_report returned status 500")

	fake.mu.Lock()
	fake.routes["GET /v1/organizations/cost_report"] = func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"starting_at":"2026-12-07T00:00:00Z","results":[{"amount":"a lot"}]}],"has_more":false}`)
	}
	fake.mu.Unlock()
	_, err = ClaudeUsage(ctx, conn, ClaudeQuery{Days: 7, Now: anthropicTestNow})
	assert.EqualError(t, err, "/v1/organizations/cost_report returned an unexpected response")

	fake.fail("GET /v1/organizations/usage_report/messages", http.StatusForbidden)
	_, err = ClaudeUsage(ctx, conn, ClaudeQuery{Days: 7, Now: anthropicTestNow})
	assert.ErrorIs(t, err, errRejected)

	// A report that never ends is cut off
	fake.mu.Lock()
	fake.routes["GET /v1/organizations/usage_report/messages"] = func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[],"has_more":true,"next_page":"again"}`)
	}
	fake.mu.Unlock()
	_, err = ClaudeUsage(ctx, conn, ClaudeQuery{Days: 7, Now: anthropicTestNow})
	assert.ErrorContains(t, err, "more pages than fit")
}

func TestCompactCount(t *testing.T) {
	for count, want := range map[int64]string{
		0: "0", 950: "950", 1000: "1K", 12_400: "12.4K", 999_400: "999.4K", 999_950: "1M",
		3_100_000: "3.1M", 2_050_000_000: "2.05B", 150_000_000: "150M",
	} {
		assert.Equal(t, want, CompactCount(count), "%d", count)
	}
}
