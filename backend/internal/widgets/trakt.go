package widgets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/nimbus/backend/internal/integrations"
)

// Personal fork (docs/PERSONAL.md): a public Trakt profile at a glance,
// read through a Trakt integration, which keeps the Client ID: the next
// episodes of the shows the user follows, what they watched last, their
// watchlist, their totals and what is trending.

const (
	// The first read is a request a show, and nobody's history changes by the
	// minute
	traktMinRefreshSeconds     = 900
	traktDefaultRefreshSeconds = 3600
)

// traktNow is the clock; tests set it
var traktNow = time.Now

type traktConfig struct {
	// Limit is the rows of each list
	Limit int `json:"limit"`
	// Hiding a part skips its requests
	HideUpcoming  bool `json:"hide_upcoming"`
	HideHistory   bool `json:"hide_history"`
	HideWatchlist bool `json:"hide_watchlist"`
	HideStats     bool `json:"hide_stats"`
	HideTrending  bool `json:"hide_trending"`
	// Without posters the widget is lists of text, and Trakt is asked less
	HidePosters bool `json:"hide_posters"`
}

type traktWidget struct{}

func init() { Register(traktWidget{}) }

func (traktWidget) Type() string { return "trakt" }

func (traktWidget) Meta() Meta {
	return Meta{
		Name:                  "Trakt",
		Category:              CategoryInfo,
		DefaultSize:           "2x2",
		AllowedSizes:          allSizes,
		IntegrationKinds:      []string{"trakt"},
		MinRefreshSeconds:     traktMinRefreshSeconds,
		DefaultRefreshSeconds: traktDefaultRefreshSeconds,
	}
}

func (traktWidget) Validate(config json.RawMessage) (json.RawMessage, error) {
	cfg, err := decodeConfig[traktConfig](config)
	if err != nil {
		return nil, err
	}
	if cfg.Limit == 0 {
		cfg.Limit = integrations.TraktDefaultLimit
	}
	if cfg.Limit < integrations.TraktMinLimit || cfg.Limit > integrations.TraktMaxLimit {
		return nil, fmt.Errorf("a list has %d to %d rows", integrations.TraktMinLimit, integrations.TraktMaxLimit)
	}
	if cfg.HideUpcoming && cfg.HideHistory && cfg.HideWatchlist && cfg.HideStats && cfg.HideTrending {
		return nil, errors.New("everything is hidden; leave a part to show")
	}
	return encodeConfig(cfg)
}

func (traktWidget) Fetch(ctx context.Context, req *FetchRequest) (any, error) {
	if req.Integration == nil {
		return nil, errors.New("this widget has no Trakt integration")
	}
	cfg, err := decodeConfig[traktConfig](req.Config)
	if err != nil {
		return nil, err
	}
	return integrations.TraktOverview(ctx, req.Integration, integrations.TraktQuery{
		Upcoming:  !cfg.HideUpcoming,
		History:   !cfg.HideHistory,
		Watchlist: !cfg.HideWatchlist,
		Stats:     !cfg.HideStats,
		Trending:  !cfg.HideTrending,
		Posters:   !cfg.HidePosters,
		Limit:     cfg.Limit,
		Now:       traktNow(),
	})
}
