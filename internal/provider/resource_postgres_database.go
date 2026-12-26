package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/fogpipe/cloud-cli/pkg/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &PostgresDatabaseResource{}
	_ resource.ResourceWithConfigure   = &PostgresDatabaseResource{}
	_ resource.ResourceWithImportState = &PostgresDatabaseResource{}
	_ resource.ResourceWithMoveState   = &PostgresDatabaseResource{}
)

func NewPostgresDatabaseResource() resource.Resource {
	return &PostgresDatabaseResource{}
}

type PostgresDatabaseResource struct {
	client *providerData
}

type PostgresDatabaseResourceModel struct {
	ID         types.String `tfsdk:"id"`
	PostgresID types.String `tfsdk:"postgres_id"`
	Name       types.String `tfsdk:"name"`
	Owner      types.String `tfsdk:"owner"`
	Status     types.String `tfsdk:"status"`
	Secrets    types.Map    `tfsdk:"secrets"`
	UsedBy     types.List   `tfsdk:"used_by"`
	CreatedAt  types.String `tfsdk:"created_at"`
}

func (r *PostgresDatabaseResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_postgres_database"
}

func (r *PostgresDatabaseResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "A database in a Postgres instance, with an owner role of the same name and a credential of its own. " +
			"Only its owner can connect to it. A Postgres instance holds the database it was created with and at most nine more. " +
			"A delete is accepted at once and carried out behind it, and is refused while an app references the database's secrets. " +
			"It was `fpcloud_instance_database`: a `moved` block from that address keeps it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "The identifier of the database (\"<postgres_id>/<name>\").",
				Computed:      true,
				PlanModifiers: keep,
			},
			"postgres_id": schema.StringAttribute{
				Description:   "The instance that holds the database.",
				Required:      true,
				PlanModifiers: replace,
			},
			"name": schema.StringAttribute{
				Description:   "The database's name in PostgreSQL, also its owner role's: lowercase letters, digits, underscores and hyphens, starting with a letter or underscore, at most 63 bytes. Never changed.",
				Required:      true,
				PlanModifiers: replace,
			},
			"owner": schema.StringAttribute{
				Description:   "The role that owns the database.",
				Computed:      true,
				PlanModifiers: keep,
			},
			"status": schema.StringAttribute{
				Description: "\"ready\", \"creating\" or \"deleting\".",
				Computed:    true,
			},
			"secrets": schema.MapAttribute{
				ElementType: types.StringType,
				Description: "Names of the project secrets holding this database's credential, by part: " +
					"`url` is `<postgres>-<name>-owner`, the owner connection URL; `password` is `<postgres>-<name>-owner-password`. " +
					"Reference one from an app's env (fpcloud_app's `secret_env`) to hand the app the database.",
				Computed: true,
			},
			"used_by": schema.ListAttribute{
				Description: "Apps whose env references one of this database's secrets.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"created_at": schema.StringAttribute{
				Description:   "When the database was created.",
				Computed:      true,
				PlanModifiers: keep,
			},
		},
	}
}

func (r *PostgresDatabaseResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*providerData)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *client.Client, got: %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *PostgresDatabaseResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan PostgresDatabaseResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.client.CreatePostgresDatabase(ctx, plan.PostgresID.ValueString(), client.CreatePostgresDatabaseRequest{Name: plan.Name.ValueString()})
	if err != nil {
		resp.Diagnostics.AddError("Error creating database", err.Error())
		return
	}
	mapPostgresDatabaseToState(ctx, plan.PostgresID.ValueString(), d, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *PostgresDatabaseResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state PostgresDatabaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.client.GetPostgresDatabase(ctx, state.PostgresID.ValueString(), state.Name.ValueString())
	if err != nil {
		if apiErr, ok := err.(*client.APIError); ok && apiErr.StatusCode == 404 {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading database", err.Error())
		return
	}
	if d.Status == "deleting" {
		resp.State.RemoveResource(ctx)
		return
	}
	mapPostgresDatabaseToState(ctx, state.PostgresID.ValueString(), d, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *PostgresDatabaseResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"Postgres databases cannot be updated in place",
		"Every argument of fpcloud_postgres_database forces replacement. This is a bug in the provider if you are seeing it.",
	)
}

func (r *PostgresDatabaseResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state PostgresDatabaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.client.DeletePostgresDatabase(ctx, state.PostgresID.ValueString(), state.Name.ValueString()); err != nil {
		if apiErr, ok := err.(*client.APIError); ok && apiErr.StatusCode == 404 {
			return
		}
		resp.Diagnostics.AddError("Error deleting database", err.Error())
	}
}

func mapPostgresDatabaseToState(ctx context.Context, postgresID string, d *client.PostgresDatabase, state *PostgresDatabaseResourceModel) {
	state.ID = types.StringValue(postgresID + "/" + d.Name)
	state.PostgresID = types.StringValue(postgresID)
	state.Name = types.StringValue(d.Name)
	state.Owner = types.StringValue(d.Owner)
	state.Status = types.StringValue(d.Status)
	state.Secrets, _ = types.MapValueFrom(ctx, types.StringType, orEmptyMap(d.Secrets))
	used := d.UsedBy
	if used == nil {
		used = []string{}
	}
	state.UsedBy, _ = types.ListValueFrom(ctx, types.StringType, used)
	state.CreatedAt = types.StringValue(d.CreatedAt.Format(time.RFC3339))
}

func (r *PostgresDatabaseResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	postgresID, name, found := strings.Cut(req.ID, "/")
	if !found || postgresID == "" || name == "" {
		resp.Diagnostics.AddError("Unexpected import identifier", fmt.Sprintf("Expected \"<postgres_id>/<name>\", got: %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("postgres_id"), postgresID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

func (r *PostgresDatabaseResource) MoveState(context.Context) []resource.StateMover {
	return []resource.StateMover{rawStateMover(r, "fpcloud_instance_database", func(int64) []func(map[string]json.RawMessage) error {
		return []func(map[string]json.RawMessage) error{renameAttribute("instance_id", "postgres_id")}
	})}
}
