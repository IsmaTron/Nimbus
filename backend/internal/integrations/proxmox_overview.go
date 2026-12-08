package integrations

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Personal fork (docs/PERSONAL.md): a Proxmox cluster at a glance, for the
// Proxmox widget. It reads what the Proxmox VE integration already reads,
// the resources of the cluster, and keeps the detail: every node, guest and
// storage with what it uses. The PVEAuditor role is enough.

// ProxmoxNode is a node. CPU is the share of its cores in use, 0 to 100;
// sizes are bytes and Uptime seconds.
type ProxmoxNode struct {
	Name    string  `json:"name"`
	Online  bool    `json:"online"`
	CPU     float64 `json:"cpu"`
	Cores   int     `json:"cores"`
	Mem     int64   `json:"mem"`
	MaxMem  int64   `json:"max_mem"`
	Disk    int64   `json:"disk"`
	MaxDisk int64   `json:"max_disk"`
	Uptime  int64   `json:"uptime"`
}

// ProxmoxGuest is a virtual machine (kind vm) or a container (kind lxc).
// Status is Proxmox's own: running, stopped, paused... CPU is the share of
// the guest's own cores in use, 0 to 100.
type ProxmoxGuest struct {
	ID     int      `json:"id"`
	Name   string   `json:"name"`
	Kind   string   `json:"kind"`
	Node   string   `json:"node"`
	Status string   `json:"status"`
	CPU    float64  `json:"cpu"`
	Cores  int      `json:"cores"`
	Mem    int64    `json:"mem"`
	MaxMem int64    `json:"max_mem"`
	Uptime int64    `json:"uptime"`
	Tags   []string `json:"tags,omitempty"`
	// Lock is the operation that holds the guest: backup, migrate, snapshot...
	Lock string `json:"lock,omitempty"`
}

// ProxmoxStorage is a storage. A shared one is listed once, not once a node.
type ProxmoxStorage struct {
	Name   string `json:"name"`
	Node   string `json:"node,omitempty"`
	Type   string `json:"type,omitempty"`
	Shared bool   `json:"shared,omitempty"`
	Active bool   `json:"active"`
	Used   int64  `json:"used"`
	Total  int64  `json:"total"`
}

// ProxmoxCount is how many guests of a kind run, out of how many
type ProxmoxCount struct {
	Running int `json:"running"`
	Total   int `json:"total"`
}

// ProxmoxReport is the cluster, or one node of it
type ProxmoxReport struct {
	// Version of Proxmox VE, "" when it could not be read
	Version    string           `json:"version"`
	Nodes      []ProxmoxNode    `json:"nodes"`
	Guests     []ProxmoxGuest   `json:"guests"`
	Storages   []ProxmoxStorage `json:"storages"`
	VMs        ProxmoxCount     `json:"vms"`
	Containers ProxmoxCount     `json:"containers"`
}

const (
	proxmoxMaxGuests   = 500
	proxmoxMaxStorages = 100
	proxmoxMaxTags     = 8
)

type proxmoxDetail struct {
	Type       string  `json:"type"`
	Node       string  `json:"node"`
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	VMID       float64 `json:"vmid"`
	Template   float64 `json:"template"`
	CPU        float64 `json:"cpu"`
	MaxCPU     float64 `json:"maxcpu"`
	Mem        float64 `json:"mem"`
	MaxMem     float64 `json:"maxmem"`
	Disk       float64 `json:"disk"`
	MaxDisk    float64 `json:"maxdisk"`
	Uptime     float64 `json:"uptime"`
	Tags       string  `json:"tags"`
	Lock       string  `json:"lock"`
	Storage    string  `json:"storage"`
	Shared     float64 `json:"shared"`
	PluginType string  `json:"plugintype"`
}

// A number Proxmox sent, as a whole one that is never negative
func proxmoxWhole(value float64) int64 {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return 0
	}
	return int64(value)
}

// The share of the cores in use as a percentage with one decimal
func proxmoxShare(fraction float64) float64 {
	if math.IsNaN(fraction) || math.IsInf(fraction, 0) || fraction < 0 {
		return 0
	}
	return math.Round(fraction*1000) / 10
}

// ProxmoxOverview reads the report. With the integration's node option it
// covers that node alone.
func ProxmoxOverview(ctx context.Context, conn *Conn) (*ProxmoxReport, error) {
	var (
		resources struct {
			Data []proxmoxDetail `json:"data"`
		}
		version struct {
			Data struct {
				Version string `json:"version"`
			} `json:"data"`
		}
		resourcesErr error
	)
	run := parallel{}
	run.do(func() {
		resourcesErr = getJSON(ctx, conn, "/api2/json/cluster/resources", proxmoxAuth(conn), &resources)
	})
	// The version is a nicety; without it the report stands
	run.do(func() { _ = getJSON(ctx, conn, "/api2/json/version", proxmoxAuth(conn), &version) })
	if err := run.wait(); err != nil {
		return nil, err
	}
	if resourcesErr != nil {
		return nil, resourcesErr
	}

	only := conn.Option("node")
	found := only == ""
	report := &ProxmoxReport{
		Version:  clip(version.Data.Version, 40),
		Nodes:    []ProxmoxNode{},
		Guests:   []ProxmoxGuest{},
		Storages: []ProxmoxStorage{},
	}
	shared := map[string]bool{}
	for _, r := range resources.Data {
		if only != "" && !strings.EqualFold(r.Node, only) {
			continue
		}
		found = true
		switch r.Type {
		case "node":
			report.Nodes = append(report.Nodes, ProxmoxNode{
				Name:    clip(r.Node, 80),
				Online:  r.Status == "online",
				CPU:     proxmoxShare(r.CPU),
				Cores:   int(proxmoxWhole(r.MaxCPU)),
				Mem:     proxmoxWhole(r.Mem),
				MaxMem:  proxmoxWhole(r.MaxMem),
				Disk:    proxmoxWhole(r.Disk),
				MaxDisk: proxmoxWhole(r.MaxDisk),
				Uptime:  proxmoxWhole(r.Uptime),
			})
		case "qemu", "lxc":
			if r.Template != 0 {
				continue
			}
			count := &report.VMs
			kind := "vm"
			if r.Type == "lxc" {
				count, kind = &report.Containers, "lxc"
			}
			count.Total++
			if r.Status == "running" {
				count.Running++
			}
			if len(report.Guests) >= proxmoxMaxGuests {
				continue
			}
			guest := ProxmoxGuest{
				ID:     int(proxmoxWhole(r.VMID)),
				Name:   clip(r.Name, 80),
				Kind:   kind,
				Node:   clip(r.Node, 80),
				Status: clip(r.Status, 40),
				CPU:    proxmoxShare(r.CPU),
				Cores:  int(proxmoxWhole(r.MaxCPU)),
				Mem:    proxmoxWhole(r.Mem),
				MaxMem: proxmoxWhole(r.MaxMem),
				Uptime: proxmoxWhole(r.Uptime),
				Lock:   clip(r.Lock, 40),
			}
			// Tags come as one text, split by ; (or by , on old versions)
			for _, tag := range strings.FieldsFunc(r.Tags, func(c rune) bool { return c == ';' || c == ',' || c == ' ' }) {
				if len(guest.Tags) < proxmoxMaxTags {
					guest.Tags = append(guest.Tags, clip(tag, 40))
				}
			}
			report.Guests = append(report.Guests, guest)
		case "storage":
			name := clip(r.Storage, 80)
			if name == "" || len(report.Storages) >= proxmoxMaxStorages {
				continue
			}
			storage := ProxmoxStorage{
				Name:   name,
				Type:   clip(r.PluginType, 40),
				Shared: r.Shared != 0,
				Active: r.Status == "available",
				Used:   proxmoxWhole(r.Disk),
				Total:  proxmoxWhole(r.MaxDisk),
			}
			if storage.Shared {
				// Every node reports it; once is enough
				if shared[name] {
					continue
				}
				shared[name] = true
			} else {
				storage.Node = clip(r.Node, 80)
			}
			report.Storages = append(report.Storages, storage)
		}
	}
	if !found {
		return nil, fmt.Errorf("node %q was not found in the cluster", only)
	}

	sort.SliceStable(report.Nodes, func(a, b int) bool { return report.Nodes[a].Name < report.Nodes[b].Name })
	sort.SliceStable(report.Guests, func(a, b int) bool { return report.Guests[a].ID < report.Guests[b].ID })
	sort.SliceStable(report.Storages, func(a, b int) bool {
		if report.Storages[a].Name != report.Storages[b].Name {
			return report.Storages[a].Name < report.Storages[b].Name
		}
		return report.Storages[a].Node < report.Storages[b].Node
	})
	return report, nil
}
