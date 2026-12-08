package widgets

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/nimbus/backend/internal/integrations"
)

// Personal fork (docs/PERSONAL.md): a Railway workspace at a glance, read
// through a Railway integration, which keeps the token: every project with
// its services and their newest deployment, and what the billing period has
// cost so far.

const (
	// A read is up to five requests, and the smallest Railway plan allows a
	// hundred an hour
	railwayMinRefreshSeconds     = 300
	railwayDefaultRefreshSeconds = 900
)

type railwayConfig struct {
	// HideUsage leaves the cost out, and with it three of the requests; for
	// a token that may not read billing
	HideUsage bool `json:"hide_usage"`
}

type railwayWidget struct{}

func init() { Register(railwayWidget{}) }

func (railwayWidget) Type() string { return "railway" }

func (railwayWidget) Meta() Meta {
	return Meta{
		Name:                  "Railway",
		Category:              CategoryInfo,
		DefaultSize:           "2x2",
		AllowedSizes:          allSizes,
		IntegrationKinds:      []string{"railway"},
		MinRefreshSeconds:     railwayMinRefreshSeconds,
		DefaultRefreshSeconds: railwayDefaultRefreshSeconds,
	}
}

func (railwayWidget) Validate(config json.RawMessage) (json.RawMessage, error) {
	cfg, err := decodeConfig[railwayConfig](config)
	if err != nil {
		return nil, err
	}
	return encodeConfig(cfg)
}

func (railwayWidget) Fetch(ctx context.Context, req *FetchRequest) (any, error) {
	if req.Integration == nil {
		return nil, errors.New("this widget has no Railway integration")
	}
	cfg, err := decodeConfig[railwayConfig](req.Config)
	if err != nil {
		return nil, err
	}
	return integrations.RailwayOverview(ctx, req.Integration, integrations.RailwayQuery{Usage: !cfg.HideUsage})
}
