package widgets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/nimbus/backend/internal/integrations"
)

// Personal fork (docs/PERSONAL.md): what the organization spent on the
// Claude API, read through a Claude (Anthropic) integration, which keeps the
// Admin API key. Anthropic closes cost once a day, so the widget refreshes
// once a day unless asked otherwise.

const (
	claudeDefaultDays = 30
	claudeMinDays     = 7
	claudeMaxDays     = 31
	// Every refresh is a dozen requests to the Admin API
	claudeMinRefreshSeconds     = 3600
	claudeDefaultRefreshSeconds = 86400
)

// claudeNow is the clock; tests set it
var claudeNow = time.Now

type claudeUsageConfig struct {
	// Days is how many closed days the report covers
	Days int `json:"days"`
	// The extras cost a request or more each; hiding one skips it
	HideKeys   bool `json:"hide_keys"`
	HideLimits bool `json:"hide_limits"`
	HideCode   bool `json:"hide_code"`
}

type claudeUsageWidget struct{}

func init() { Register(claudeUsageWidget{}) }

func (claudeUsageWidget) Type() string { return "claude_usage" }

func (claudeUsageWidget) Meta() Meta {
	return Meta{
		Name:                  "Claude usage",
		Category:              CategoryInfo,
		DefaultSize:           "2x2",
		AllowedSizes:          allSizes,
		IntegrationKinds:      []string{"anthropic"},
		MinRefreshSeconds:     claudeMinRefreshSeconds,
		DefaultRefreshSeconds: claudeDefaultRefreshSeconds,
	}
}

func (claudeUsageWidget) Validate(config json.RawMessage) (json.RawMessage, error) {
	cfg, err := decodeConfig[claudeUsageConfig](config)
	if err != nil {
		return nil, err
	}
	if cfg.Days == 0 {
		cfg.Days = claudeDefaultDays
	}
	if cfg.Days < claudeMinDays || cfg.Days > claudeMaxDays {
		return nil, fmt.Errorf("the report covers %d to %d days", claudeMinDays, claudeMaxDays)
	}
	return encodeConfig(cfg)
}

func (claudeUsageWidget) Fetch(ctx context.Context, req *FetchRequest) (any, error) {
	if req.Integration == nil {
		return nil, errors.New("this widget has no Claude integration")
	}
	cfg, err := decodeConfig[claudeUsageConfig](req.Config)
	if err != nil {
		return nil, err
	}
	return integrations.ClaudeUsage(ctx, req.Integration, integrations.ClaudeQuery{
		Days:   cfg.Days,
		Now:    claudeNow(),
		Keys:   !cfg.HideKeys,
		Limits: !cfg.HideLimits,
		Code:   !cfg.HideCode,
	})
}
