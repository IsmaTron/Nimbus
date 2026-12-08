package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/nimbus/backend/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const proxmoxTestToken = "nimbus@pve!ro=abc-123"

// A homelab of one node with two machines, three containers, a template and
// three storages, as /cluster/resources lists it, and a second node that is off
const proxmoxTestResources = `{"data":[
	{"type":"node","node":"pve","status":"online","cpu":0.1234,"maxcpu":16,"mem":17179869184,"maxmem":68719476736,"disk":21474836480,"maxdisk":107374182400,"uptime":1036800},
	{"type":"node","node":"pve2","status":"offline","maxcpu":8},
	{"type":"qemu","node":"pve","vmid":130,"name":"bazzite","status":"stopped","template":0,"maxcpu":8,"maxmem":17179869184},
	{"type":"qemu","node":"pve","vmid":100,"name":"desarrollo","status":"running","template":0,"cpu":0.5,"maxcpu":8,"mem":8589934592,"maxmem":17179869184,"uptime":86400,"tags":"gpu;dev","lock":"backup"},
	{"type":"qemu","node":"pve","vmid":9000,"name":"plantilla","status":"stopped","template":1},
	{"type":"lxc","node":"pve","vmid":113,"name":"docker","status":"running","cpu":0.02,"maxcpu":4,"mem":2147483648,"maxmem":4294967296,"uptime":3600},
	{"type":"lxc","node":"pve","vmid":110,"name":"step-ca","status":"running","cpu":0,"maxcpu":1,"mem":104857600,"maxmem":536870912,"uptime":3600},
	{"type":"lxc","node":"pve2","vmid":200,"name":"viejo","status":"stopped","maxcpu":1},
	{"type":"storage","node":"pve","storage":"local-lvm","status":"available","plugintype":"lvmthin","shared":0,"disk":53687091200,"maxdisk":214748364800},
	{"type":"storage","node":"pve","storage":"nas","status":"available","plugintype":"nfs","shared":1,"disk":1099511627776,"maxdisk":4398046511104},
	{"type":"storage","node":"pve2","storage":"nas","status":"available","plugintype":"nfs","shared":1,"disk":1099511627776,"maxdisk":4398046511104},
	{"type":"storage","node":"pve2","storage":"local","status":"unknown","plugintype":"dir","shared":0},
	{"type":"sdn","node":"pve","sdn":"localnetwork","status":"ok"}
]}`

func newFakeProxmox(t *testing.T, version http.HandlerFunc) *Conn {
	t.Helper()
	auth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "PVEAPIToken="+proxmoxTestToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			next(w, r)
		}
	}
	if version == nil {
		version = func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"data":{"version":"8.4.1","release":"8.4"}}`)
		}
	}
	server := fakeApp(t, map[string]http.HandlerFunc{
		"GET /api2/json/version":           auth(version),
		"GET /api2/json/cluster/resources": auth(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, proxmoxTestResources) }),
	})
	return newTestConn(server.URL, models.IntegrationCredentials{Token: proxmoxTestToken})
}

func TestProxmoxOverview(t *testing.T) {
	conn := newFakeProxmox(t, nil)
	report, err := ProxmoxOverview(context.Background(), conn)
	require.NoError(t, err)
	encoded, err := json.Marshal(report)
	require.NoError(t, err)
	// Guests by ID, without the template; the shared storage once
	assert.JSONEq(t, `{
		"version":"8.4.1",
		"nodes":[
			{"name":"pve","online":true,"cpu":12.3,"cores":16,"mem":17179869184,"max_mem":68719476736,"disk":21474836480,"max_disk":107374182400,"uptime":1036800},
			{"name":"pve2","online":false,"cpu":0,"cores":8,"mem":0,"max_mem":0,"disk":0,"max_disk":0,"uptime":0}
		],
		"guests":[
			{"id":100,"name":"desarrollo","kind":"vm","node":"pve","status":"running","cpu":50,"cores":8,"mem":8589934592,"max_mem":17179869184,"uptime":86400,"tags":["gpu","dev"],"lock":"backup"},
			{"id":110,"name":"step-ca","kind":"lxc","node":"pve","status":"running","cpu":0,"cores":1,"mem":104857600,"max_mem":536870912,"uptime":3600},
			{"id":113,"name":"docker","kind":"lxc","node":"pve","status":"running","cpu":2,"cores":4,"mem":2147483648,"max_mem":4294967296,"uptime":3600},
			{"id":130,"name":"bazzite","kind":"vm","node":"pve","status":"stopped","cpu":0,"cores":8,"mem":0,"max_mem":17179869184,"uptime":0},
			{"id":200,"name":"viejo","kind":"lxc","node":"pve2","status":"stopped","cpu":0,"cores":1,"mem":0,"max_mem":0,"uptime":0}
		],
		"storages":[
			{"name":"local","node":"pve2","type":"dir","active":false,"used":0,"total":0},
			{"name":"local-lvm","node":"pve","type":"lvmthin","active":true,"used":53687091200,"total":214748364800},
			{"name":"nas","type":"nfs","shared":true,"active":true,"used":1099511627776,"total":4398046511104}
		],
		"vms":{"running":1,"total":2},
		"containers":{"running":2,"total":3}
	}`, string(encoded))
}

func TestProxmoxOverview_Node(t *testing.T) {
	conn := newFakeProxmox(t, nil)
	ctx := context.Background()

	// The node option of the integration narrows the report too
	conn.Options = json.RawMessage(`{"node":"PVE2"}`)
	report, err := ProxmoxOverview(ctx, conn)
	require.NoError(t, err)
	require.Len(t, report.Nodes, 1)
	assert.Equal(t, "pve2", report.Nodes[0].Name)
	assert.False(t, report.Nodes[0].Online)
	assert.Equal(t, ProxmoxCount{Running: 0, Total: 0}, report.VMs)
	assert.Equal(t, ProxmoxCount{Running: 0, Total: 1}, report.Containers)
	assert.Len(t, report.Storages, 2)

	conn.Options = json.RawMessage(`{"node":"pve9"}`)
	_, err = ProxmoxOverview(ctx, conn)
	assert.EqualError(t, err, `node "pve9" was not found in the cluster`)
}

func TestProxmoxOverview_Errors(t *testing.T) {
	ctx := context.Background()

	// Without the version the report stands
	conn := newFakeProxmox(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	report, err := ProxmoxOverview(ctx, conn)
	require.NoError(t, err)
	assert.Empty(t, report.Version)
	assert.Len(t, report.Guests, 5)

	wrong := newTestConn(conn.BaseURL, models.IntegrationCredentials{Token: "bad"})
	_, err = ProxmoxOverview(ctx, wrong)
	assert.ErrorIs(t, err, errRejected)
}

func TestProxmoxNumbers(t *testing.T) {
	assert.Equal(t, 12.3, proxmoxShare(0.1234))
	assert.Equal(t, 100.0, proxmoxShare(1))
	assert.Zero(t, proxmoxShare(-0.5))
	assert.Equal(t, int64(42), proxmoxWhole(42.9))
	assert.Zero(t, proxmoxWhole(-1))
}
