package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nimbus/backend/internal/models"
)

// Personal fork (docs/PERSONAL.md): what an organization spent on the Claude
// API, read with an Admin API key. It only reads reports (usage, cost, keys,
// rate limits); it never calls a model. A tile shows the spend; the Claude
// usage widget shows the whole report.
//
// Anthropic closes cost per UTC day, so the reports here end at the last
// midnight UTC and a refresh a day is all the data can use.
type anthropic struct{}

func init() { Register(anthropic{}) }

func (anthropic) Kind() string { return "anthropic" }

const (
	anthropicVersion = "2023-06-01"
	// The reports give 31 daily buckets a page at most
	anthropicMaxDays     = 31
	anthropicDefaultDays = 30
	// Pages of one report; a personal organization fits in one or two
	anthropicMaxPages = 20
	// Claude Code analytics come a day a request
	anthropicCodeDays = 7
	anthropicMaxKeys  = 12
	// Models of one rate-limit group that are kept
	anthropicMaxLimitModels = 60
)

func (anthropic) Meta() Meta {
	return Meta{
		Name:        "Claude (Anthropic)",
		Icon:        "claude-ai",
		DefaultPort: 443,
		AuthTypes:   []string{models.IntegrationAuthAPIKey},
		KPIs: []KPI{
			{Key: "spend", Label: "30 days", Unit: "$"},
			{Key: "yesterday", Label: "Yesterday", Unit: "$"},
			{Key: "tokens", Label: "Tokens"},
		},
		URLHint:  "https://api.anthropic.com",
		Hint:     "An Admin API key (sk-ant-admin...) from the Claude Console; the organization needs one. It only reads usage and cost reports.",
		ReadOnly: true,
		// Cost closes once a day
		DefaultRefreshSeconds: 86400,
		MinRefreshSeconds:     3600,
	}
}

const anthropicAdminPrefix = "sk-ant-admin"

// anthropicGet GETs path and decodes the JSON answer into v. An answer that
// is not a 200 becomes an error with the path, the status and what Anthropic
// said about it: "the credentials were rejected" alone does not tell a wrong
// key from a key that may not read reports. Nothing of the request is in it.
func anthropicGet(ctx context.Context, conn *Conn, path string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, conn.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", conn.Creds.APIKey)
	req.Header.Set("anthropic-version", anthropicVersion)

	resp, err := conn.Client.Do(req)
	if err != nil {
		return transportError(ctx, path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		reason := anthropicReason(resp)
		if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
			return fmt.Errorf("%s returned status %d%s", pathOnly(path), resp.StatusCode, reason)
		}
		hint := ""
		if !strings.HasPrefix(conn.Creds.APIKey, anthropicAdminPrefix) {
			hint = ". The reports need an Admin API key, which starts with " + anthropicAdminPrefix + "; this looks like another kind of key"
		}
		return fmt.Errorf("%w: %s returned status %d%s%s", errRejected, pathOnly(path), resp.StatusCode, reason, hint)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBodyBytes)).Decode(v); err != nil {
		if isTimeout(ctx, err) {
			return fmt.Errorf("%s took too long to answer", pathOnly(path))
		}
		return fmt.Errorf("%s returned an unexpected response", pathOnly(path))
	}
	return nil
}

// anthropicReason is what an error answer says, as " (type: message)", or
// "" when it says nothing readable
func anthropicReason(resp *http.Response) string {
	var reply struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	// An error answer is a few lines; more than that is not one
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&reply); err != nil {
		return ""
	}
	kind, message := clip(strings.TrimSpace(reply.Error.Type), 60), clip(strings.TrimSpace(reply.Error.Message), 240)
	switch {
	case kind != "" && message != "":
		return " (" + kind + ": " + message + ")"
	case kind != "" || message != "":
		return " (" + kind + message + ")"
	}
	return ""
}

// ClaudeTokens are the tokens of a day, a model or the whole report
type ClaudeTokens struct {
	// Input is the input that was not read from the cache
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
}

// Total is every token of the four kinds
func (t ClaudeTokens) Total() int64 { return t.Input + t.Output + t.CacheRead + t.CacheWrite }

func (t *ClaudeTokens) add(o ClaudeTokens) {
	t.Input += o.Input
	t.Output += o.Output
	t.CacheRead += o.CacheRead
	t.CacheWrite += o.CacheWrite
}

// ClaudeDay is one closed UTC day. Cost is in US dollars.
type ClaudeDay struct {
	Date string  `json:"date"` // 2026-12-07
	Cost float64 `json:"cost"`
	ClaudeTokens
}

// ClaudeModel is what one model took in the report
type ClaudeModel struct {
	Model string  `json:"model"`
	Cost  float64 `json:"cost"`
	ClaudeTokens
}

// ClaudeKey is one API key and the tokens spent with it. Console is the
// usage without a key: the Console's own playground.
type ClaudeKey struct {
	Name    string `json:"name"`
	Status  string `json:"status,omitempty"`
	Tokens  int64  `json:"tokens"`
	Console bool   `json:"console,omitempty"`
}

// ClaudeLimit is one rate-limit group, e.g. a family of models. Limits maps
// a limiter (requests_per_minute, input_tokens_per_minute, ...) to its value.
type ClaudeLimit struct {
	Name   string             `json:"name"`
	Kind   string             `json:"kind"`
	Limits map[string]float64 `json:"limits"`
	// Models are the models of a family, aliases included; the widget shows
	// the families in use first
	Models []string `json:"models,omitempty"`
}

// ClaudeCode sums the Claude Code analytics of the last Days closed days
type ClaudeCode struct {
	Days         int     `json:"days"`
	Sessions     int64   `json:"sessions"`
	LinesAdded   int64   `json:"lines_added"`
	LinesRemoved int64   `json:"lines_removed"`
	Commits      int64   `json:"commits"`
	PullRequests int64   `json:"pull_requests"`
	Cost         float64 `json:"cost"`
}

// ClaudeTotals sums the report. OtherCost is the part of Cost no model
// carries: web search, code execution.
type ClaudeTotals struct {
	Cost        float64 `json:"cost"`
	OtherCost   float64 `json:"other_cost"`
	WebSearches int64   `json:"web_searches"`
	ClaudeTokens
}

// ClaudeReport is the usage of an organization over Days closed UTC days
type ClaudeReport struct {
	Organization string `json:"organization"`
	Days         int    `json:"days"`
	// Until is the last day in the report
	Until string `json:"until"`
	// Daily runs from old to new and has every day, also the ones without use
	Daily  []ClaudeDay   `json:"daily"`
	Totals ClaudeTotals  `json:"totals"`
	Models []ClaudeModel `json:"models"`
	// Keys, Limits and Code are nil when they were not asked for
	Keys   []ClaudeKey   `json:"keys"`
	Limits []ClaudeLimit `json:"limits"`
	Code   *ClaudeCode   `json:"code"`
	// Failed names the extras (keys, limits, code) that could not be read;
	// the rest of the report stands
	Failed []string `json:"failed,omitempty"`
}

// ClaudeQuery says what a report holds
type ClaudeQuery struct {
	// Days is how many closed days, 1 to 31; 0 means 30
	Days int
	// Now is the moment the report is made; the zero value means now
	Now time.Time
	// Keys, Limits and Code add the extras, a request or more each
	Keys, Limits, Code bool
}

// ClaudeUsage reads the report. Usage and cost must both answer; an extra
// that fails is named in Failed.
func ClaudeUsage(ctx context.Context, conn *Conn, query ClaudeQuery) (*ClaudeReport, error) {
	days := query.Days
	if days == 0 {
		days = anthropicDefaultDays
	}
	if days < 1 || days > anthropicMaxDays {
		return nil, fmt.Errorf("a report covers 1 to %d days", anthropicMaxDays)
	}
	now := query.Now
	if now.IsZero() {
		now = time.Now()
	}
	// The day in course is not closed yet
	end := now.UTC().Truncate(24 * time.Hour)
	start := end.AddDate(0, 0, -days)

	report := &ClaudeReport{Days: days, Until: end.AddDate(0, 0, -1).Format(time.DateOnly)}
	var (
		usage                       *claudeUsage
		cost                        *claudeCost
		usageErr, costErr           error
		keysErr, limitsErr, codeErr error
		keys                        []claudeAPIKey
	)
	run := parallel{}
	run.do(func() { usage, usageErr = anthropicUsage(ctx, conn, start, end, query.Keys) })
	run.do(func() { cost, costErr = anthropicCost(ctx, conn, start, end) })
	run.do(func() { report.Organization = anthropicOrganization(ctx, conn) })
	if query.Keys {
		run.do(func() { keys, keysErr = anthropicKeys(ctx, conn) })
	}
	if query.Limits {
		run.do(func() { report.Limits, limitsErr = anthropicLimits(ctx, conn) })
	}
	if query.Code {
		run.do(func() { report.Code, codeErr = anthropicCode(ctx, conn, end) })
	}
	if err := run.wait(); err != nil {
		return nil, err
	}
	if err := errors.Join(usageErr, costErr); err != nil {
		// Both fail the same way when the key is wrong; say it once
		if usageErr != nil {
			return nil, usageErr
		}
		return nil, costErr
	}

	report.Daily = make([]ClaudeDay, 0, days)
	for day := start; day.Before(end); day = day.AddDate(0, 0, 1) {
		date := day.Format(time.DateOnly)
		tokens := usage.days[date]
		report.Daily = append(report.Daily, ClaudeDay{Date: date, Cost: roundCost(cost.days[date]), ClaudeTokens: tokens})
		report.Totals.add(tokens)
	}
	report.Totals.Cost = roundCost(cost.total)
	report.Totals.OtherCost = roundCost(cost.other)
	report.Totals.WebSearches = usage.webSearches
	report.Models = claudeModels(usage, cost)

	if query.Keys {
		if keysErr != nil {
			report.Failed = append(report.Failed, "keys")
		} else {
			report.Keys = claudeKeys(keys, usage)
		}
	}
	if query.Limits && limitsErr != nil {
		report.Limits = nil
		report.Failed = append(report.Failed, "limits")
	}
	if query.Code && codeErr != nil {
		report.Code = nil
		report.Failed = append(report.Failed, "code")
	}
	return report, nil
}

// parallel runs the requests of a report side by side; a panic in one is
// the report's error instead of the server's end
type parallel struct {
	wg  sync.WaitGroup
	mu  sync.Mutex
	err error
}

func (p *parallel) do(fn func()) {
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		defer func() {
			if r := recover(); r != nil {
				p.mu.Lock()
				p.err = fmt.Errorf("crashed: %v", r)
				p.mu.Unlock()
			}
		}()
		fn()
	}()
}

func (p *parallel) wait() error {
	p.wg.Wait()
	return p.err
}

// Costs are kept to the hundredth of a cent, which is finer than a bill
func roundCost(dollars float64) float64 {
	return math.Round(dollars*10000) / 10000
}

// anthropicPages GETs a report page by page; each gets the page before it
// in next_page
func anthropicPages[T any](ctx context.Context, conn *Conn, path string, query url.Values, each func(T)) error {
	for page := 0; page < anthropicMaxPages; page++ {
		var reply struct {
			Data     []T     `json:"data"`
			HasMore  bool    `json:"has_more"`
			NextPage *string `json:"next_page"`
		}
		if err := anthropicGet(ctx, conn, path+"?"+query.Encode(), &reply); err != nil {
			return err
		}
		for _, item := range reply.Data {
			each(item)
		}
		if !reply.HasMore || reply.NextPage == nil || *reply.NextPage == "" {
			return nil
		}
		query.Set("page", *reply.NextPage)
	}
	return fmt.Errorf("%s has more pages than fit", path)
}

func anthropicRange(start, end time.Time) url.Values {
	return url.Values{
		"starting_at":  {start.Format(time.RFC3339)},
		"ending_at":    {end.Format(time.RFC3339)},
		"bucket_width": {"1d"},
		"limit":        {strconv.Itoa(anthropicMaxDays)},
	}
}

type claudeUsage struct {
	days        map[string]ClaudeTokens
	models      map[string]ClaudeTokens
	keys        map[string]int64 // by API key ID; "" is the Console
	webSearches int64
}

type anthropicUsageBucket struct {
	StartingAt time.Time `json:"starting_at"`
	Results    []struct {
		APIKeyID      *string `json:"api_key_id"`
		Model         *string `json:"model"`
		Uncached      int64   `json:"uncached_input_tokens"`
		CacheRead     int64   `json:"cache_read_input_tokens"`
		Output        int64   `json:"output_tokens"`
		CacheCreation struct {
			Hour    int64 `json:"ephemeral_1h_input_tokens"`
			Minutes int64 `json:"ephemeral_5m_input_tokens"`
		} `json:"cache_creation"`
		ServerToolUse struct {
			WebSearches int64 `json:"web_search_requests"`
		} `json:"server_tool_use"`
	} `json:"results"`
}

// anthropicUsage reads the tokens by day and model, and by key when asked
func anthropicUsage(ctx context.Context, conn *Conn, start, end time.Time, byKey bool) (*claudeUsage, error) {
	query := anthropicRange(start, end)
	query.Add("group_by[]", "model")
	if byKey {
		query.Add("group_by[]", "api_key_id")
	}
	usage := &claudeUsage{days: map[string]ClaudeTokens{}, models: map[string]ClaudeTokens{}, keys: map[string]int64{}}
	err := anthropicPages(ctx, conn, "/v1/organizations/usage_report/messages", query, func(bucket anthropicUsageBucket) {
		date := bucket.StartingAt.UTC().Format(time.DateOnly)
		for _, result := range bucket.Results {
			tokens := ClaudeTokens{
				Input:      result.Uncached,
				Output:     result.Output,
				CacheRead:  result.CacheRead,
				CacheWrite: result.CacheCreation.Hour + result.CacheCreation.Minutes,
			}
			day := usage.days[date]
			day.add(tokens)
			usage.days[date] = day

			model := usage.models[deref(result.Model)]
			model.add(tokens)
			usage.models[deref(result.Model)] = model

			usage.keys[deref(result.APIKeyID)] += tokens.Total()
			usage.webSearches += result.ServerToolUse.WebSearches
		}
	})
	if err != nil {
		return nil, err
	}
	return usage, nil
}

type claudeCost struct {
	days   map[string]float64
	models map[string]float64
	total  float64
	// other is the cost no model carries
	other float64
}

type anthropicCostBucket struct {
	StartingAt time.Time `json:"starting_at"`
	Results    []struct {
		// Amount is a decimal string in cents
		Amount string  `json:"amount"`
		Model  *string `json:"model"`
	} `json:"results"`
}

// anthropicCost reads the cost in dollars by day and model
func anthropicCost(ctx context.Context, conn *Conn, start, end time.Time) (*claudeCost, error) {
	query := anthropicRange(start, end)
	// Grouped by description every line names its model
	query.Add("group_by[]", "description")
	cost := &claudeCost{days: map[string]float64{}, models: map[string]float64{}}
	var bad error
	err := anthropicPages(ctx, conn, "/v1/organizations/cost_report", query, func(bucket anthropicCostBucket) {
		date := bucket.StartingAt.UTC().Format(time.DateOnly)
		for _, result := range bucket.Results {
			cents, err := strconv.ParseFloat(result.Amount, 64)
			if err != nil || math.IsNaN(cents) || math.IsInf(cents, 0) {
				bad = errors.New("/v1/organizations/cost_report returned an unexpected response")
				continue
			}
			dollars := cents / 100
			cost.days[date] += dollars
			cost.total += dollars
			if model := deref(result.Model); model != "" {
				cost.models[model] += dollars
			} else {
				cost.other += dollars
			}
		}
	})
	if err != nil {
		return nil, err
	}
	if bad != nil {
		return nil, bad
	}
	return cost, nil
}

func deref(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

// claudeModels merges tokens and cost by model, the dearest first
func claudeModels(usage *claudeUsage, cost *claudeCost) []ClaudeModel {
	byName := map[string]*ClaudeModel{}
	model := func(name string) *ClaudeModel {
		if byName[name] == nil {
			byName[name] = &ClaudeModel{Model: name}
		}
		return byName[name]
	}
	for name, tokens := range usage.models {
		if name != "" {
			model(name).ClaudeTokens = tokens
		}
	}
	for name, dollars := range cost.models {
		model(name).Cost = roundCost(dollars)
	}
	models := make([]ClaudeModel, 0, len(byName))
	for _, m := range byName {
		if m.Cost != 0 || m.Total() != 0 {
			models = append(models, *m)
		}
	}
	sort.Slice(models, func(a, b int) bool {
		if models[a].Cost != models[b].Cost {
			return models[a].Cost > models[b].Cost
		}
		if models[a].Total() != models[b].Total() {
			return models[a].Total() > models[b].Total()
		}
		return models[a].Model < models[b].Model
	})
	return models
}

type claudeAPIKey struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

func anthropicKeys(ctx context.Context, conn *Conn) ([]claudeAPIKey, error) {
	var reply struct {
		Data []claudeAPIKey `json:"data"`
	}
	// The newest thousand; the widget shows a dozen
	err := anthropicGet(ctx, conn, "/v1/organizations/api_keys?limit=1000", &reply)
	return reply.Data, err
}

// claudeKeys lists the keys that are active or were used, the most used
// first. Only names and tokens: never the key, nor the hint of it.
func claudeKeys(keys []claudeAPIKey, usage *claudeUsage) []ClaudeKey {
	list := make([]ClaudeKey, 0, len(keys)+1)
	known := map[string]bool{}
	for _, key := range keys {
		known[key.ID] = true
		tokens := usage.keys[key.ID]
		if key.Status != "active" && tokens == 0 {
			continue
		}
		list = append(list, ClaudeKey{Name: clip(key.Name, 80), Status: key.Status, Tokens: tokens})
	}
	// Usage of keys the list no longer has counts as one line
	var gone int64
	for id, tokens := range usage.keys {
		switch {
		case id == "":
			if tokens > 0 {
				list = append(list, ClaudeKey{Console: true, Tokens: tokens})
			}
		case !known[id]:
			gone += tokens
		}
	}
	if gone > 0 {
		list = append(list, ClaudeKey{Status: "deleted", Tokens: gone})
	}
	sort.SliceStable(list, func(a, b int) bool {
		if list[a].Tokens != list[b].Tokens {
			return list[a].Tokens > list[b].Tokens
		}
		return strings.ToLower(list[a].Name) < strings.ToLower(list[b].Name)
	})
	if len(list) > anthropicMaxKeys {
		list = list[:anthropicMaxKeys]
	}
	return list
}

func anthropicLimits(ctx context.Context, conn *Conn) ([]ClaudeLimit, error) {
	type entry struct {
		Group struct {
			Type        string `json:"type"`
			DisplayName string `json:"display_name"`
		} `json:"group"`
		GroupType string   `json:"group_type"`
		Models    []string `json:"models"`
		Limits    []struct {
			Type  string  `json:"type"`
			Value float64 `json:"value"`
		} `json:"limits"`
	}
	limits := []ClaudeLimit{}
	err := anthropicPages(ctx, conn, "/v1/organizations/rate_limits", url.Values{}, func(e entry) {
		limit := ClaudeLimit{Name: clip(e.Group.DisplayName, 80), Kind: e.Group.Type, Limits: map[string]float64{}}
		if limit.Kind == "" {
			limit.Kind = e.GroupType
		}
		if limit.Name == "" {
			limit.Name = limit.Kind
		}
		for _, l := range e.Limits {
			if l.Type != "" {
				limit.Limits[clip(l.Type, 60)] = l.Value
			}
		}
		for _, model := range e.Models {
			if model != "" && len(limit.Models) < anthropicMaxLimitModels {
				limit.Models = append(limit.Models, clip(model, 80))
			}
		}
		if limit.Name != "" && len(limit.Limits) > 0 {
			limits = append(limits, limit)
		}
	})
	if err != nil {
		return nil, err
	}
	// Model families first, by name
	sort.SliceStable(limits, func(a, b int) bool {
		modelA, modelB := limits[a].Kind == "model_group", limits[b].Kind == "model_group"
		if modelA != modelB {
			return modelA
		}
		return limits[a].Name < limits[b].Name
	})
	return limits, nil
}

// anthropicCode sums the Claude Code analytics of the days before end. It
// is nil when nobody used Claude Code with the organization's keys: use
// under a Pro or Max plan never shows here.
func anthropicCode(ctx context.Context, conn *Conn, end time.Time) (*ClaudeCode, error) {
	type record struct {
		Core struct {
			Sessions int64 `json:"num_sessions"`
			Lines    struct {
				Added   int64 `json:"added"`
				Removed int64 `json:"removed"`
			} `json:"lines_of_code"`
			Commits      int64 `json:"commits_by_claude_code"`
			PullRequests int64 `json:"pull_requests_by_claude_code"`
		} `json:"core_metrics"`
		Models []struct {
			EstimatedCost struct {
				// Amount is in cents
				Amount float64 `json:"amount"`
			} `json:"estimated_cost"`
		} `json:"model_breakdown"`
	}
	var (
		mu      sync.Mutex
		code    = ClaudeCode{Days: anthropicCodeDays}
		records int
		first   error
	)
	run := parallel{}
	for i := 1; i <= anthropicCodeDays; i++ {
		day := end.AddDate(0, 0, -i).Format(time.DateOnly)
		run.do(func() {
			query := url.Values{"starting_at": {day}, "limit": {"1000"}}
			err := anthropicPages(ctx, conn, "/v1/organizations/usage_report/claude_code", query, func(r record) {
				mu.Lock()
				defer mu.Unlock()
				records++
				code.Sessions += r.Core.Sessions
				code.LinesAdded += r.Core.Lines.Added
				code.LinesRemoved += r.Core.Lines.Removed
				code.Commits += r.Core.Commits
				code.PullRequests += r.Core.PullRequests
				for _, model := range r.Models {
					code.Cost += model.EstimatedCost.Amount / 100
				}
			})
			if err != nil {
				mu.Lock()
				if first == nil {
					first = err
				}
				mu.Unlock()
			}
		})
	}
	if err := run.wait(); err != nil {
		return nil, err
	}
	if first != nil {
		return nil, first
	}
	if records == 0 {
		return nil, nil
	}
	code.Cost = roundCost(code.Cost)
	return &code, nil
}

// anthropicOrganization is the organization's name, "" when it can't be read
func anthropicOrganization(ctx context.Context, conn *Conn) string {
	var reply struct {
		Name string `json:"name"`
	}
	if err := anthropicGet(ctx, conn, "/v1/organizations/me", &reply); err != nil {
		return ""
	}
	return clip(reply.Name, 80)
}

// Test checks the key the way the widget uses it: the organization, and a
// day of each of the two reports. A key can answer the first and be refused
// the reports, and then the widget would fail after a test that passed.
func (anthropic) Test(ctx context.Context, conn *Conn) error {
	var reply struct {
		ID string `json:"id"`
	}
	if err := anthropicGet(ctx, conn, "/v1/organizations/me", &reply); err != nil {
		return err
	}
	if reply.ID == "" {
		return errors.New("/v1/organizations/me returned an unexpected response")
	}
	end := time.Now().UTC().Truncate(24 * time.Hour)
	day := anthropicRange(end.AddDate(0, 0, -1), end)
	day.Set("limit", "1")
	for _, path := range []string{"/v1/organizations/usage_report/messages", "/v1/organizations/cost_report"} {
		var report struct {
			Data []json.RawMessage `json:"data"`
		}
		if err := anthropicGet(ctx, conn, path+"?"+day.Encode(), &report); err != nil {
			return err
		}
	}
	return nil
}

func (anthropic) Fetch(ctx context.Context, conn *Conn) (*Payload, error) {
	report, err := ClaudeUsage(ctx, conn, ClaudeQuery{Days: anthropicDefaultDays})
	if err != nil {
		return nil, err
	}
	yesterday := 0.0
	if len(report.Daily) > 0 {
		yesterday = report.Daily[len(report.Daily)-1].Cost
	}
	return &Payload{KPIs: map[string]any{
		"spend":     roundCents(report.Totals.Cost),
		"yesterday": roundCents(yesterday),
		"tokens":    CompactCount(report.Totals.Total()),
	}}, nil
}

func roundCents(dollars float64) float64 {
	return math.Round(dollars*100) / 100
}

// CompactCount writes a count the short way: 950, 12.4K, 3.1M, 2.05B
func CompactCount(count int64) string {
	units := []struct {
		size float64
		name string
	}{{1e9, "B"}, {1e6, "M"}, {1e3, "K"}}
	value := float64(count)
	for _, unit := range units {
		// A hair under the unit rounds up to it: 999,950 is 1M, not 1000K
		if math.Round(math.Abs(value)/unit.size*1000)/1000 >= 1 {
			scaled := value / unit.size
			decimals := 1
			if math.Abs(scaled) < 10 {
				decimals = 2
			}
			text := strconv.FormatFloat(scaled, 'f', decimals, 64)
			text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
			return text + unit.name
		}
	}
	return strconv.FormatInt(count, 10)
}
