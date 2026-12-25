package provider

import (
	"context"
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
	_ resource.Resource                = &InstanceDatabaseResource{}
	_ resource.ResourceWithConfigure   = &InstanceDatabaseResource{}
	_ resource.ResourceWithImportState = &InstanceDatabaseResource{}
)

func NewInstanceDatabaseResource() resource.Resource {
	return &InstanceDatabaseResource{}
}

type InstanceDatabaseResource struct {
	client *providerData
}

type InstanceDatabaseResourceModel struct {
	ID         types.String `tfsdk:"id"`
	InstanceID types.String `tfsdk:"instance_id"`
	Name       types.String `tfsdk:"name"`
	Owner      types.String `tfsdk:"owner"`
	Status     types.String `tfsdk:"status"`
	Secrets    types.Map    `tfsdk:"secrets"`
	UsedBy     types.List   `tfsdk:"used_by"`
	CreatedAt  types.String `tfsdk:"created_at"`
}

func (r *InstanceDatabaseResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance_database"
}

func (r *InstanceDatabaseResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "A database in a managed instance, with an owner role of the same name and a credential of its own. " +
			"Only its owner can connect to it. An instance holds the database it was created with and at most nine more. " +
			"A delete is accepted at once and carried out behind it, and is refused while an app references the database's secrets.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "The identifier of the database (\"<instance_id>/<name>\").",
				Computed:      true,
				PlanModifiers: keep,
			},
			"instance_id": schema.StringAttribute{
				Description:   "The instance that holds the database.",
				Required:      true,
				PlanModifiers: replace,
			},
			"name": schema.StringAttribute{
				Description:   "The database's name in PostgreSQL, also its owner role's: lowercase letters, digits and underscores, starting with a letter or underscore, at most 63 bytes. Never changed.",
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
					"`url` is `<instance>-<name>-owner`, the owner connection URL; `password` is `<instance>-<name>-owner-password`. " +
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

func (r *InstanceDatabaseResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *InstanceDatabaseResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan InstanceDatabaseResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.client.CreateInstanceDatabase(ctx, plan.InstanceID.ValueString(), client.CreateInstanceDatabaseRequest{Name: plan.Name.ValueString()})
	if err != nil {
		resp.Diagnostics.AddError("Error creating instance database", err.Error())
		return
	}
	mapInstanceDatabaseToState(ctx, plan.InstanceID.ValueString(), d, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *InstanceDatabaseResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state InstanceDatabaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.client.GetInstanceDatabase(ctx, state.InstanceID.ValueString(), state.Name.ValueString())
	if err != nil {
		if apiErr, ok := err.(*client.APIError); ok && apiErr.StatusCode == 404 {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading instance database", err.Error())
		return
	}
	if d.Status == "deleting" {
		resp.State.RemoveResource(ctx)
		return
	}
	mapInstanceDatabaseToState(ctx, state.InstanceID.ValueString(), d, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *InstanceDatabaseResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"Instance databases cannot be updated in place",
		"Every argument of fpcloud_instance_database forces replacement. This is a bug in the provider if you are seeing it.",
	)
}

func (r *InstanceDatabaseResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state InstanceDatabaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.client.DeleteInstanceDatabase(ctx, state.InstanceID.ValueString(), state.Name.ValueString()); err != nil {
		if apiErr, ok := err.(*client.APIError); ok && apiErr.StatusCode == 404 {
			return
		}
		resp.Diagnostics.AddError("Error deleting instance database", err.Error())
	}
}

func mapInstanceDatabaseToState(ctx context.Context, instanceID string, d *client.InstanceDatabase, state *InstanceDatabaseResourceModel) {
	state.ID = types.StringValue(instanceID + "/" + d.Name)
	state.InstanceID = types.StringValue(instanceID)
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

func (r *InstanceDatabaseResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	instanceID, name, found := strings.Cut(req.ID, "/")
	if !found || instanceID == "" || name == "" {
		resp.Diagnostics.AddError("Unexpected import identifier", fmt.Sprintf("Expected \"<instance_id>/<name>\", got: %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("instance_id"), instanceID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}
