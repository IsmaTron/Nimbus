package widgets

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/nimbus/backend/internal/integrations"
)

// Personal fork (docs/PERSONAL.md): a Proxmox cluster at a glance, read
// through a Proxmox VE integration, which keeps the API token: the nodes
// with what they use, every virtual machine and container, and the storage.

const (
	// A read is two requests to a server on the LAN
	proxmoxMinRefreshSeconds     = 15
	proxmoxDefaultRefreshSeconds = 60
)

type proxmoxConfig struct {
	// HideStopped leaves out the guests that are not running
	HideStopped bool `json:"hide_stopped"`
	HideStorage bool `json:"hide_storage"`
}

type proxmoxWidget struct{}

func init() { Register(proxmoxWidget{}) }

func (proxmoxWidget) Type() string { return "proxmox" }

func (proxmoxWidget) Meta() Meta {
	return Meta{
		Name:                  "Proxmox",
		Category:              CategoryInfo,
		DefaultSize:           "2x2",
		AllowedSizes:          allSizes,
		IntegrationKinds:      []string{"proxmox"},
		MinRefreshSeconds:     proxmoxMinRefreshSeconds,
		DefaultRefreshSeconds: proxmoxDefaultRefreshSeconds,
	}
}

func (proxmoxWidget) Validate(config json.RawMessage) (json.RawMessage, error) {
	cfg, err := decodeConfig[proxmoxConfig](config)
	if err != nil {
		return nil, err
	}
	return encodeConfig(cfg)
}

func (proxmoxWidget) Fetch(ctx context.Context, req *FetchRequest) (any, error) {
	if req.Integration == nil {
		return nil, errors.New("this widget has no Proxmox integration")
	}
	cfg, err := decodeConfig[proxmoxConfig](req.Config)
	if err != nil {
		return nil, err
	}
	report, err := integrations.ProxmoxOverview(ctx, req.Integration)
	if err != nil {
		return nil, err
	}
	// The counts keep the stopped guests; only the list loses them
	if cfg.HideStopped {
		running := report.Guests[:0]
		for _, guest := range report.Guests {
			if guest.Status == "running" {
				running = append(running, guest)
			}
		}
		report.Guests = running
	}
	if cfg.HideStorage {
		report.Storages = []integrations.ProxmoxStorage{}
	}
	return report, nil
}
