package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &PostgresDataSource{}

// PostgresDataSource defines the data source implementation.
type PostgresDataSource struct {
	client *providerData
}

// PostgresDataSourceModel describes the data source data model.
type PostgresDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	ProjectID   types.String `tfsdk:"project_id"`
	Name        types.String `tfsdk:"name"`
	Database    types.String `tfsdk:"database"`
	DisplayName types.String `tfsdk:"display_name"`
	Engine      types.String `tfsdk:"engine"`
	Version     types.String `tfsdk:"version"`
	Status      types.String `tfsdk:"status"`
	CPU         types.String `tfsdk:"cpu"`
	Memory      types.String `tfsdk:"memory"`
	Storage     types.String `tfsdk:"storage"`
	Host        types.String `tfsdk:"host"`
	ReadHost    types.String `tfsdk:"read_host"`
	PoolHost    types.String `tfsdk:"pool_host"`
	Port        types.Int64  `tfsdk:"port"`
	CreatedAt   types.String `tfsdk:"created_at"`
}

// NewPostgresDataSource returns a new PostgresDataSource.
func NewPostgresDataSource() datasource.DataSource {
	return &PostgresDataSource{}
}

func (d *PostgresDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_postgres"
}

func (d *PostgresDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Use this data source to read a Fogpipe Postgres instance by ID.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The instance ID.",
				Required:    true,
			},
			"project_id": schema.StringAttribute{
				Description: "The ID of the project this instance belongs to.",
				Computed:    true,
			},
			"name": schema.StringAttribute{
				Description: "The instance name.",
				Computed:    true,
			},
			"database": schema.StringAttribute{
				Description: "The database the instance was created with, owned by the role of the same name.",
				Computed:    true,
			},
			"display_name": schema.StringAttribute{
				Description: "The human-readable display name.",
				Computed:    true,
			},
			"engine": schema.StringAttribute{
				Description: "The instance engine (e.g. postgres).",
				Computed:    true,
			},
			"version": schema.StringAttribute{
				Description: "The instance engine version.",
				Computed:    true,
			},
			"status": schema.StringAttribute{
				Description: "Where the instance stands: `provisioning`, `running`, `degraded` when the platform " +
					"has not been managing it for longer than a switchover or a restart takes, `unknown` when " +
					"its state could not be read just now, `deleting`.",
				Computed: true,
			},
			// The size is read from the live cluster, so it reports what the
			// instance actually runs under, whoever last changed it.
			"cpu": schema.StringAttribute{
				Description: "CPU request/limit the instance runs under (e.g. \"500m\").",
				Computed:    true,
			},
			"memory": schema.StringAttribute{
				Description: "Memory request/limit the instance runs under (e.g. \"2Gi\").",
				Computed:    true,
			},
			"storage": schema.StringAttribute{
				Description: "Persistent volume size the instance runs under (e.g. \"10Gi\").",
				Computed:    true,
			},
			"host": schema.StringAttribute{
				Description: "Cluster-internal hostname of the instance's primary. Not reachable from " +
					"outside the cluster.",
				Computed: true,
			},
			"read_host": schema.StringAttribute{
				Description: "Cluster-internal hostname of the instance's REPLICA, an address of the instance's own, on the same `port` and with the same credential — a replica is not a second identity. Every Postgres instance has one: its replica is included. **Reads here can be stale**: replication is asynchronous, so a read-your-own-write can miss; send anything that must see everything committed so far to `host`. Empty when the platform cannot derive a replica endpoint for the instance, which means there is none — never fall back to `host` under this name.",
				Computed:    true,
			},
			"pool_host": schema.StringAttribute{
				Description: "Cluster-internal hostname of the instance's pooler, PgBouncer in front of the primary, an address of the instance's own, on the same `port` and with the same credential. Empty while the pooler is off.",
				Computed:    true,
			},
			"port": schema.Int64Attribute{
				Description: "The instance port.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "The creation timestamp of the instance.",
				Computed:    true,
			},
		},
	}
}

func (d *PostgresDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	c, ok := req.ProviderData.(*providerData)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *providerData, got: %T.", req.ProviderData),
		)
		return
	}

	d.client = c
}

func (d *PostgresDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data PostgresDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	db, err := d.client.GetPostgres(ctx, data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read Postgres",
			fmt.Sprintf("Could not read instance ID %s: %s", data.ID.ValueString(), err),
		)
		return
	}

	// Map response to model.
	data.ID = types.StringValue(db.ID)
	data.ProjectID = types.StringValue(db.ProjectID)
	data.Name = types.StringValue(db.Name)
	data.Database = types.StringValue(db.Database)
	data.DisplayName = types.StringValue(db.DisplayName)
	data.Engine = types.StringValue(db.Engine)
	data.Version = types.StringValue(db.Version)
	data.Status = types.StringValue(db.Status)
	data.CPU = types.StringValue(db.CPU)
	data.Memory = types.StringValue(db.Memory)
	data.Storage = types.StringValue(db.Storage)
	// These are on the API response and always were; they used to be hardcoded
	// empty here, with a comment asserting the API did not expose them.
	data.Host = types.StringValue(db.Host)
	// Empty means the instance has no derivable replica endpoint, and is carried
	// through as empty rather than falling back to Host: a config wiring this into
	// an app would otherwise send stale-tolerant reads to the primary while the
	// attribute claimed a replica served them (fogpipe/cloud-workspace#862).
	data.ReadHost = types.StringValue(db.ReadHost)
	data.PoolHost = types.StringValue(db.PoolHost)
	data.Port = types.Int64Value(int64(db.Port))
	data.CreatedAt = types.StringValue(db.CreatedAt.Format("2006-01-02T15:04:05Z"))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
