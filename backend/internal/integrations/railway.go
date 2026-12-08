package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/nimbus/backend/internal/models"
)

// railway reads a Railway workspace over the public GraphQL API: its
// projects and services, whether their latest deployments failed, and what
// the billing period has cost so far. With a Project ID it looks at that
// project alone. It never calls the services themselves, so a sleeping
// service stays asleep, and it only sends queries, never a mutation.
type railway struct{}

func init() { Register(railway{}) }

func (railway) Kind() string { return "railway" }

const railwayUUID = `[0-9a-fA-F\-]{36}`

func (railway) Meta() Meta {
	return Meta{
		Name:        "Railway",
		Icon:        "railway",
		DefaultPort: 443,
		// An account or workspace token
		AuthTypes: []string{models.IntegrationAuthToken},
		KPIs: []KPI{
			{Key: "services", Label: "Services"},
			{Key: "failed", Label: "Failed"},
			{Key: "deployed", Label: "Last deploy"},
			{Key: "spend", Label: "This period", Unit: "$", Without: "project"},
		},
		Options: []Option{{
			Key:         "project",
			Label:       "Project ID",
			Help:        "Only this project (Project settings, General). Empty: every project of the workspace. A project token does not work here: use an account token.",
			Placeholder: "00000000-0000-0000-0000-000000000000",
			MaxLength:   36,
			Pattern:     railwayUUID,
		}, {
			Key:         "workspace",
			Label:       "Workspace ID",
			Help:        "Needed with a workspace token, or to pick one of several workspaces. Empty: the first workspace of the account.",
			Placeholder: "00000000-0000-0000-0000-000000000000",
			MaxLength:   36,
			Pattern:     railwayUUID,
		}},
		URLHint: "https://backboard.railway.com",
		// A read is two to five requests and the smallest plan allows a
		// hundred an hour
		DefaultRefreshSeconds: 900,
		MinRefreshSeconds:     300,
	}
}

const (
	railwayPath = "/graphql/v2"
	// Projects of a workspace that are read
	railwayMaxProjects = 100
	railwayStateKey    = "workspace"
)

// Railway's list prices, as its own CLI has them: a month is 43,200 minutes,
// and usage comes in vCPU-minutes, GB-minutes and GB.
const (
	railwayMinutesInMonth = 43200.0
	railwayPriceVCPU      = 20.0 / railwayMinutesInMonth
	railwayPriceMemoryGB  = 10.0 / railwayMinutesInMonth
	railwayPriceEgressGB  = 0.05
	railwayPriceDiskGB    = 0.15 / railwayMinutesInMonth
	railwayPriceBackupGB  = railwayPriceDiskGB
)

var railwayMeasurements = []string{"MEMORY_USAGE_GB", "CPU_USAGE", "NETWORK_TX_GB", "DISK_USAGE_GB", "BACKUP_USAGE_GB"}

// railwayGraphQL sends a query and decodes its data. GraphQL reports errors
// with status 200.
func railwayGraphQL(ctx context.Context, conn *Conn, query string, variables map[string]any, data any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return err
	}
	var reply struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
		Data json.RawMessage `json:"data"`
	}
	err = doRequest(ctx, conn, http.MethodPost, railwayPath, bytes.NewReader(body),
		func(r *http.Request) {
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", "Bearer "+conn.Creds.Token)
		},
		func(resp *http.Response) error { return json.NewDecoder(resp.Body).Decode(&reply) })
	if err != nil {
		return err
	}
	if len(reply.Errors) > 0 {
		message := reply.Errors[0].Message
		if lower := strings.ToLower(message); strings.Contains(lower, "not authorized") || strings.Contains(lower, "unauthorized") {
			return errRejected
		}
		return fmt.Errorf("%s answered: %s", railwayPath, clip(message, 200))
	}
	if len(reply.Data) == 0 || string(reply.Data) == "null" || json.Unmarshal(reply.Data, data) != nil {
		return fmt.Errorf("%s returned an unexpected response", railwayPath)
	}
	return nil
}

const railwayProjectQuery = `query($id: String!) {
  project(id: $id) { services { edges { node { id } } } }
  deployments(first: 100, input: {projectId: $id}) { edges { node { serviceId status createdAt } } }
}`

// projectKPIs are the figures of one project, from its last hundred
// deployments
func (railway) projectKPIs(ctx context.Context, conn *Conn) (map[string]any, error) {
	var data struct {
		Project *struct {
			Services struct {
				Edges []struct {
					Node struct {
						ID string `json:"id"`
					} `json:"node"`
				} `json:"edges"`
			} `json:"services"`
		} `json:"project"`
		Deployments struct {
			Edges []struct {
				Node struct {
					ServiceID string    `json:"serviceId"`
					Status    string    `json:"status"`
					CreatedAt time.Time `json:"createdAt"`
				} `json:"node"`
			} `json:"edges"`
		} `json:"deployments"`
	}
	if err := railwayGraphQL(ctx, conn, railwayProjectQuery, map[string]any{"id": conn.Option("project")}, &data); err != nil {
		return nil, err
	}
	if data.Project == nil {
		return nil, errors.New("the project was not found")
	}

	// The newest deployment of each service decides whether it failed
	type latest struct {
		at     time.Time
		failed bool
	}
	perService := map[string]latest{}
	var newest time.Time
	for _, edge := range data.Deployments.Edges {
		d := edge.Node
		if d.CreatedAt.After(newest) {
			newest = d.CreatedAt
		}
		if current, seen := perService[d.ServiceID]; !seen || d.CreatedAt.After(current.at) {
			perService[d.ServiceID] = latest{at: d.CreatedAt, failed: railwayFailed(d.Status)}
		}
	}
	failed := 0
	for _, service := range perService {
		if service.failed {
			failed++
		}
	}
	return map[string]any{
		"services": len(data.Project.Services.Edges),
		"failed":   failed,
		"deployed": railwayDeployed(newest),
	}, nil
}

func railwayFailed(status string) bool { return status == "FAILED" || status == "CRASHED" }

func railwayDeployed(at time.Time) string {
	if at.IsZero() {
		return "-"
	}
	return at.UTC().Format("2 Jan 15:04") + " UTC"
}

// railwayWorkspace is the workspace the integration reads: the one of its
// option, or the first of the account, which is asked once and remembered
func railwayWorkspace(ctx context.Context, conn *Conn) (string, error) {
	if id := conn.Option("workspace"); id != "" {
		return id, nil
	}
	if conn.State != nil {
		if id, ok := conn.State.Get(railwayStateKey); ok {
			return id, nil
		}
	}
	var data struct {
		Me struct {
			Workspaces []struct {
				ID string `json:"id"`
			} `json:"workspaces"`
		} `json:"me"`
	}
	if err := railwayGraphQL(ctx, conn, `query { me { workspaces { id } } }`, nil, &data); err != nil {
		if errors.Is(err, errRejected) {
			// A workspace token is valid and still can't ask who it is
			return "", fmt.Errorf("%w. With a workspace token, set the Workspace ID option", err)
		}
		return "", err
	}
	if len(data.Me.Workspaces) == 0 || data.Me.Workspaces[0].ID == "" {
		return "", errors.New("the account has no workspace")
	}
	id := data.Me.Workspaces[0].ID
	if conn.State != nil {
		conn.State.Set(railwayStateKey, id)
	}
	return id, nil
}

// RailwayService is a service and its newest deployment. Status is Railway's
// own, in lower case (success, failed, crashed, sleeping, building, ...), ""
// when it was never deployed. Cost is in US dollars, at list prices.
type RailwayService struct {
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	DeployedAt string  `json:"deployed_at,omitempty"`
	Cost       float64 `json:"cost"`
}

// RailwayProject is a project with its services. Deleted is the usage of
// projects that are gone and still count in the period, as one line.
type RailwayProject struct {
	Name     string           `json:"name"`
	Cost     float64          `json:"cost"`
	Deleted  bool             `json:"deleted,omitempty"`
	Services []RailwayService `json:"services"`
}

// RailwayCost splits a cost by what was used
type RailwayCost struct {
	CPU    float64 `json:"cpu"`
	Memory float64 `json:"memory"`
	Egress float64 `json:"egress"`
	Volume float64 `json:"volume"`
	Backup float64 `json:"backup"`
}

// RailwayUsage is the billing period so far. Current is what Railway counts;
// Estimated is its forecast for the end of the period, nil when it gave none.
type RailwayUsage struct {
	Start     string      `json:"start"`
	End       string      `json:"end"`
	Current   float64     `json:"current"`
	Estimated *float64    `json:"estimated"`
	SoftLimit *float64    `json:"soft_limit"`
	HardLimit *float64    `json:"hard_limit"`
	OverLimit bool        `json:"over_limit"`
	Breakdown RailwayCost `json:"breakdown"`
}

// RailwayReport is a workspace: its projects, dearest first, and its usage
type RailwayReport struct {
	Workspace string           `json:"workspace"`
	Projects  []RailwayProject `json:"projects"`
	Services  int              `json:"services"`
	Failed    int              `json:"failed"`
	// LastDeploy is the newest deployment of all, "" when there is none
	LastDeploy string `json:"last_deploy"`
	// Usage is nil when it was not asked for or could not be read
	Usage *RailwayUsage `json:"usage"`
	// Unread names what could not be read (usage); the rest stands
	Unread []string `json:"unread,omitempty"`
}

// RailwayQuery says what a report holds
type RailwayQuery struct {
	// Usage adds the cost of the period: three requests more
	Usage bool
}

const railwayProjectsQuery = `query($workspaceId: String!, $first: Int!) {
  workspace(workspaceId: $workspaceId) { name }
  projects(first: $first, workspaceId: $workspaceId) { edges { node {
    id name
    services { edges { node { id name } } }
    environments { edges { node {
      isEphemeral
      serviceInstances { edges { node { serviceId latestDeployment { status createdAt } } } }
    } } }
  } } }
}`

type railwayProjectNode struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Services struct {
		Edges []struct {
			Node struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"node"`
		} `json:"edges"`
	} `json:"services"`
	Environments struct {
		Edges []struct {
			Node struct {
				IsEphemeral      bool `json:"isEphemeral"`
				ServiceInstances struct {
					Edges []struct {
						Node struct {
							ServiceID        string `json:"serviceId"`
							LatestDeployment *struct {
								Status    string    `json:"status"`
								CreatedAt time.Time `json:"createdAt"`
							} `json:"latestDeployment"`
						} `json:"node"`
					} `json:"edges"`
				} `json:"serviceInstances"`
			} `json:"node"`
		} `json:"edges"`
	} `json:"environments"`
}

const railwayCustomerQuery = `query($workspaceId: String!) {
  workspace(workspaceId: $workspaceId) { customer {
    currentUsage
    billingPeriod { start end }
    usageLimit { softLimit hardLimit isOverLimit }
  } }
}`

type railwayCustomer struct {
	CurrentUsage  float64 `json:"currentUsage"`
	BillingPeriod struct {
		Start string `json:"start"`
		End   string `json:"end"`
	} `json:"billingPeriod"`
	UsageLimit *struct {
		SoftLimit   *float64 `json:"softLimit"`
		HardLimit   *float64 `json:"hardLimit"`
		IsOverLimit bool     `json:"isOverLimit"`
	} `json:"usageLimit"`
}

const railwayUsageQuery = `query($workspaceId: String!, $measurements: [MetricMeasurement!]!, $startDate: DateTime!, $endDate: DateTime!) {
  usage(workspaceId: $workspaceId, measurements: $measurements, groupBy: [PROJECT_ID, SERVICE_ID], startDate: $startDate, endDate: $endDate, includeDeleted: true) {
    measurement value tags { projectId serviceId }
  }
}`

const railwayEstimateQuery = `query($workspaceId: String!, $measurements: [MetricMeasurement!]!) {
  estimatedUsage(workspaceId: $workspaceId, measurements: $measurements, includeDeleted: true) { measurement estimatedValue }
}`

// add counts an amount of a measurement at its list price
func (c *RailwayCost) add(measurement string, amount float64) {
	switch measurement {
	case "CPU_USAGE":
		c.CPU += amount * railwayPriceVCPU
	case "MEMORY_USAGE_GB":
		c.Memory += amount * railwayPriceMemoryGB
	case "NETWORK_TX_GB":
		c.Egress += amount * railwayPriceEgressGB
	case "DISK_USAGE_GB":
		c.Volume += amount * railwayPriceDiskGB
	case "BACKUP_USAGE_GB":
		c.Backup += amount * railwayPriceBackupGB
	}
}

func (c RailwayCost) total() float64 { return c.CPU + c.Memory + c.Egress + c.Volume + c.Backup }

func (c RailwayCost) rounded() RailwayCost {
	return RailwayCost{CPU: roundCost(c.CPU), Memory: roundCost(c.Memory), Egress: roundCost(c.Egress), Volume: roundCost(c.Volume), Backup: roundCost(c.Backup)}
}

type railwayUsageRow struct {
	Measurement string  `json:"measurement"`
	Value       float64 `json:"value"`
	Tags        struct {
		ProjectID *string `json:"projectId"`
		ServiceID *string `json:"serviceId"`
	} `json:"tags"`
}

// railwayPeriod reads the usage of the billing period: the customer first,
// for the dates, then the usage and the forecast side by side
func railwayPeriod(ctx context.Context, conn *Conn, workspace string) (*RailwayUsage, []railwayUsageRow, error) {
	var account struct {
		Workspace struct {
			Customer railwayCustomer `json:"customer"`
		} `json:"workspace"`
	}
	if err := railwayGraphQL(ctx, conn, railwayCustomerQuery, map[string]any{"workspaceId": workspace}, &account); err != nil {
		return nil, nil, err
	}
	customer := account.Workspace.Customer
	usage := &RailwayUsage{Start: customer.BillingPeriod.Start, End: customer.BillingPeriod.End, Current: customer.CurrentUsage}
	if limit := customer.UsageLimit; limit != nil {
		usage.SoftLimit, usage.HardLimit, usage.OverLimit = railwayLimit(limit.SoftLimit), railwayLimit(limit.HardLimit), limit.IsOverLimit
	}

	var (
		rows struct {
			Usage []railwayUsageRow `json:"usage"`
		}
		estimate struct {
			EstimatedUsage []struct {
				Measurement    string  `json:"measurement"`
				EstimatedValue float64 `json:"estimatedValue"`
			} `json:"estimatedUsage"`
		}
		rowsErr, estimateErr error
	)
	run := parallel{}
	run.do(func() {
		rowsErr = railwayGraphQL(ctx, conn, railwayUsageQuery, map[string]any{
			"workspaceId": workspace, "measurements": railwayMeasurements,
			"startDate": customer.BillingPeriod.Start, "endDate": customer.BillingPeriod.End,
		}, &rows)
	})
	run.do(func() {
		estimateErr = railwayGraphQL(ctx, conn, railwayEstimateQuery, map[string]any{
			"workspaceId": workspace, "measurements": railwayMeasurements,
		}, &estimate)
	})
	if err := run.wait(); err != nil {
		return nil, nil, err
	}
	if rowsErr != nil {
		return nil, nil, rowsErr
	}

	var metered RailwayCost
	for _, row := range rows.Usage {
		metered.add(row.Measurement, row.Value)
	}
	usage.Breakdown = metered.rounded()
	// The forecast is of metered usage; what Railway counts beyond it so far
	// (a plan's fee) is in the bill at the end too
	if estimateErr == nil && len(estimate.EstimatedUsage) > 0 {
		var forecast RailwayCost
		for _, row := range estimate.EstimatedUsage {
			forecast.add(row.Measurement, row.EstimatedValue)
		}
		estimated := roundCost(forecast.total() + max(0, customer.CurrentUsage-metered.total()))
		usage.Estimated = &estimated
	}
	usage.Current = roundCost(usage.Current)
	return usage, rows.Usage, nil
}

// railwayLimit is a usage limit in dollars, nil when none is set: Railway
// answers 0 for an alert that was never configured
func railwayLimit(dollars *float64) *float64 {
	if dollars == nil || *dollars <= 0 {
		return nil
	}
	return dollars
}

// RailwayOverview reads the report. The projects must answer; usage that
// can't be read (a token without billing) is named in Unread.
func RailwayOverview(ctx context.Context, conn *Conn, query RailwayQuery) (*RailwayReport, error) {
	workspace, err := railwayWorkspace(ctx, conn)
	if err != nil {
		return nil, err
	}

	var (
		data struct {
			Workspace struct {
				Name string `json:"name"`
			} `json:"workspace"`
			Projects struct {
				Edges []struct {
					Node railwayProjectNode `json:"node"`
				} `json:"edges"`
			} `json:"projects"`
		}
		dataErr, usageErr error
		usage             *RailwayUsage
		rows              []railwayUsageRow
	)
	run := parallel{}
	run.do(func() {
		dataErr = railwayGraphQL(ctx, conn, railwayProjectsQuery, map[string]any{"workspaceId": workspace, "first": railwayMaxProjects}, &data)
	})
	if query.Usage {
		run.do(func() { usage, rows, usageErr = railwayPeriod(ctx, conn, workspace) })
	}
	if err := run.wait(); err != nil {
		return nil, err
	}
	if dataErr != nil {
		return nil, dataErr
	}

	report := &RailwayReport{Workspace: clip(data.Workspace.Name, 80), Projects: []RailwayProject{}}
	if query.Usage {
		if usageErr != nil {
			report.Unread = append(report.Unread, "usage")
		} else {
			report.Usage = usage
		}
	}

	// Cost by project and by service
	byProject, byService := map[string]*RailwayCost{}, map[string]*RailwayCost{}
	cost := func(costs map[string]*RailwayCost, id *string) *RailwayCost {
		key := deref(id)
		if costs[key] == nil {
			costs[key] = &RailwayCost{}
		}
		return costs[key]
	}
	for _, row := range rows {
		cost(byProject, row.Tags.ProjectID).add(row.Measurement, row.Value)
		cost(byService, row.Tags.ServiceID).add(row.Measurement, row.Value)
	}

	only := conn.Option("project")
	known := map[string]bool{}
	var newest time.Time
	for _, edge := range data.Projects.Edges {
		node := edge.Node
		known[node.ID] = true
		if only != "" && !strings.EqualFold(node.ID, only) {
			continue
		}
		// The newest deployment of a service over its lasting environments
		type deployment struct {
			status string
			at     time.Time
		}
		latest := map[string]deployment{}
		for _, environment := range node.Environments.Edges {
			if environment.Node.IsEphemeral {
				continue
			}
			for _, instance := range environment.Node.ServiceInstances.Edges {
				d := instance.Node.LatestDeployment
				if d == nil {
					continue
				}
				if current, seen := latest[instance.Node.ServiceID]; !seen || d.CreatedAt.After(current.at) {
					latest[instance.Node.ServiceID] = deployment{status: d.Status, at: d.CreatedAt}
				}
			}
		}

		project := RailwayProject{Name: clip(node.Name, 80), Services: []RailwayService{}}
		if c := byProject[node.ID]; c != nil {
			project.Cost = roundCost(c.total())
		}
		for _, serviceEdge := range node.Services.Edges {
			service := RailwayService{Name: clip(serviceEdge.Node.Name, 80)}
			if c := byService[serviceEdge.Node.ID]; c != nil {
				service.Cost = roundCost(c.total())
			}
			if d, deployed := latest[serviceEdge.Node.ID]; deployed {
				service.Status = strings.ToLower(clip(d.status, 40))
				service.DeployedAt = d.at.UTC().Format(time.RFC3339)
				if d.at.After(newest) {
					newest = d.at
				}
				if railwayFailed(d.status) {
					report.Failed++
				}
			}
			project.Services = append(project.Services, service)
		}
		sort.SliceStable(project.Services, func(a, b int) bool {
			if project.Services[a].Cost != project.Services[b].Cost {
				return project.Services[a].Cost > project.Services[b].Cost
			}
			return strings.ToLower(project.Services[a].Name) < strings.ToLower(project.Services[b].Name)
		})
		report.Services += len(project.Services)
		report.Projects = append(report.Projects, project)
	}
	sort.SliceStable(report.Projects, func(a, b int) bool {
		if report.Projects[a].Cost != report.Projects[b].Cost {
			return report.Projects[a].Cost > report.Projects[b].Cost
		}
		return strings.ToLower(report.Projects[a].Name) < strings.ToLower(report.Projects[b].Name)
	})
	// Projects that are gone still count in the period
	if only == "" {
		gone := 0.0
		for id, c := range byProject {
			if !known[id] {
				gone += c.total()
			}
		}
		if gone = roundCost(gone); gone > 0 {
			report.Projects = append(report.Projects, RailwayProject{Deleted: true, Cost: gone, Services: []RailwayService{}})
		}
	}
	if !newest.IsZero() {
		report.LastDeploy = newest.UTC().Format(time.RFC3339)
	}
	return report, nil
}

func (r railway) Test(ctx context.Context, conn *Conn) error {
	if conn.Option("project") != "" {
		_, err := r.projectKPIs(ctx, conn)
		return err
	}
	_, err := RailwayOverview(ctx, conn, RailwayQuery{})
	return err
}

func (r railway) Fetch(ctx context.Context, conn *Conn) (*Payload, error) {
	if conn.Option("project") != "" {
		kpis, err := r.projectKPIs(ctx, conn)
		if err != nil {
			return nil, err
		}
		return &Payload{KPIs: kpis}, nil
	}
	report, err := RailwayOverview(ctx, conn, RailwayQuery{})
	if err != nil {
		return nil, err
	}
	kpis := map[string]any{"services": report.Services, "failed": report.Failed, "deployed": "-", "spend": "-"}
	if at, err := time.Parse(time.RFC3339, report.LastDeploy); err == nil {
		kpis["deployed"] = railwayDeployed(at)
	}
	// The spend is one request more; a token without billing leaves it out
	workspace, err := railwayWorkspace(ctx, conn)
	if err == nil {
		var data struct {
			Workspace struct {
				Customer struct {
					CurrentUsage float64 `json:"currentUsage"`
				} `json:"customer"`
			} `json:"workspace"`
		}
		query := `query($workspaceId: String!) { workspace(workspaceId: $workspaceId) { customer { currentUsage } } }`
		if railwayGraphQL(ctx, conn, query, map[string]any{"workspaceId": workspace}, &data) == nil {
			kpis["spend"] = roundCents(data.Workspace.Customer.CurrentUsage)
		}
	}
	return &Payload{KPIs: kpis}, nil
}
