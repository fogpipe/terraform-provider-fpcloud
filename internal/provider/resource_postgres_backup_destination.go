package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/fogpipe/cloud-cli/pkg/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &PostgresBackupDestinationResource{}
	_ resource.ResourceWithConfigure   = &PostgresBackupDestinationResource{}
	_ resource.ResourceWithImportState = &PostgresBackupDestinationResource{}
	_ resource.ResourceWithMoveState   = &PostgresBackupDestinationResource{}
)

// NewPostgresBackupDestinationResource returns a new backup-destination resource.
func NewPostgresBackupDestinationResource() resource.Resource {
	return &PostgresBackupDestinationResource{}
}

// PostgresBackupDestinationResource manages a Postgres instance's external (BYOB) backup
// destination — the customer's own bucket a Postgres instance backs up directly to.
type PostgresBackupDestinationResource struct {
	client *providerData
}

// PostgresBackupDestinationResourceModel describes the resource data model.
type PostgresBackupDestinationResourceModel struct {
	ID              types.String `tfsdk:"id"`
	PostgresID      types.String `tfsdk:"postgres_id"`
	Provider        types.String `tfsdk:"provider_type"`
	Bucket          types.String `tfsdk:"bucket"`
	Region          types.String `tfsdk:"region"`
	Prefix          types.String `tfsdk:"prefix"`
	FlatLayout      types.Bool   `tfsdk:"flat_layout"`
	RoleARN         types.String `tfsdk:"role_arn"`
	WIFProvider     types.String `tfsdk:"wif_provider"`
	ServiceAccount  types.String `tfsdk:"service_account"`
	Audience        types.String `tfsdk:"audience"`
	Endpoint        types.String `tfsdk:"endpoint"`
	AccessKeyID     types.String `tfsdk:"access_key_id"`
	SecretAccessKey types.String `tfsdk:"secret_access_key"`
	Schedule        types.String `tfsdk:"schedule"`
	Enabled         types.Bool   `tfsdk:"enabled"`
	LastRunAt       types.String `tfsdk:"last_run_at"`
	LastRunStatus   types.String `tfsdk:"last_run_status"`
	Subject         types.String `tfsdk:"subject"`
	// What the platform proved about the dumps, beside what it uploaded
	// (ADR-160, fogpipe/cloud-workspace#775).
	LastRestoredAt       types.String `tfsdk:"last_restored_at"`
	LastRestoreAttemptAt types.String `tfsdk:"last_restore_attempt_at"`
	LastRestoreError     types.String `tfsdk:"last_restore_error"`
}

func (r *PostgresBackupDestinationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_postgres_backup_destination"
}

func (r *PostgresBackupDestinationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Postgres instance's external (bring-your-own-bucket) backup destination. " +
			"It was `fpcloud_instance_backup_destination`, and before that `fpcloud_database_backup_destination`: a `moved` block from either address keeps it. " +
			"Keyless via OIDC federation for AWS (role_arn) and GCP (wif_provider + service_account), " +
			"or a static key for any S3-compatible store (provider \"s3\": endpoint + access_key_id + secret_access_key) " +
			"— Cloudflare R2, Backblaze B2, Hetzner Object Storage, Garage.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The identifier of the backup destination (equals the instance ID).",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"postgres_id": schema.StringAttribute{
				Description: "The instance this backup destination belongs to.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"provider_type": schema.StringAttribute{
				Description: "Backup provider: \"aws\" (keyless, role_arn), \"gcp\" (keyless, wif_provider + service_account), or \"s3\" (static key, endpoint + access_key_id + secret_access_key). Named provider_type because \"provider\" is a reserved Terraform argument.",
				Required:    true,
			},
			"bucket": schema.StringAttribute{
				Description: "The destination bucket name.",
				Required:    true,
			},
			"region": schema.StringAttribute{
				Description: "Bucket region. Required for aws; optional for s3 (e.g. \"auto\" for Cloudflare R2).",
				Optional:    true,
			},
			"prefix": schema.StringAttribute{
				Description: "Optional key prefix within the bucket.",
				Optional:    true,
			},
			"flat_layout": schema.BoolAttribute{
				// The default lives in the schema because the API already
				// treats absent as false: without it a null config value comes
				// back false after apply, which Terraform rejects as an
				// inconsistent result.
				Description: "Skip the <project>/<instance> nesting fpcloud otherwise adds after prefix, so objects land at prefix/ (bucket root when prefix is also unset). Defaults to false (today's nested layout).",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"role_arn": schema.StringAttribute{
				Description: "aws: the IAM role ARN assumed via web identity.",
				Optional:    true,
			},
			"wif_provider": schema.StringAttribute{
				Description: "gcp: the workload-identity provider resource.",
				Optional:    true,
			},
			"service_account": schema.StringAttribute{
				Description: "gcp: the target service-account email to impersonate.",
				Optional:    true,
			},
			"audience": schema.StringAttribute{
				Description: "Optional OIDC token audience (provider default otherwise).",
				Optional:    true,
			},
			"endpoint": schema.StringAttribute{
				Description: "s3: the custom endpoint URL (e.g. https://<acct>.r2.cloudflarestorage.com).",
				Optional:    true,
			},
			"access_key_id": schema.StringAttribute{
				Description: "s3: the static access key id.",
				Optional:    true,
			},
			"secret_access_key": schema.StringAttribute{
				Description: "s3: the static secret access key. Write-only — never returned by the API; the stored value is preserved across reads.",
				Optional:    true,
				Sensitive:   true,
			},
			"schedule": schema.StringAttribute{
				Description: "Cron schedule for automatic backups; empty = on-demand only.",
				Optional:    true,
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the backup destination is enabled.",
				Computed:    true,
			},
			"last_run_at": schema.StringAttribute{
				Description: "Timestamp of the last backup run.",
				Computed:    true,
			},
			"last_run_status": schema.StringAttribute{
				Description: "Status of the last backup run.",
				Computed:    true,
			},
			"subject": schema.StringAttribute{
				Description: "The OIDC subject the instance's backup token carries, for `aws` and `gcp`: the value to pin the AWS role trust policy or GCP workload identity binding to. Empty for `s3`, which presents no token.",
				Computed:    true,
			},
			"last_restored_at": schema.StringAttribute{
				Description: "When the platform's restore drill last restored this destination's latest scheduled dump into a scratch copy and answered a query from it — what was proved, beside what was uploaded. Empty until the first successful drill; always empty for an on-demand destination, which is not drilled.",
				Computed:    true,
			},
			"last_restore_attempt_at": schema.StringAttribute{
				Description: "When the restore drill last tried this destination's dump, whether or not it succeeded.",
				Computed:    true,
			},
			"last_restore_error": schema.StringAttribute{
				Description: "What the latest restore drill attempt failed with; empty when it succeeded or none has run.",
				Computed:    true,
			},
		},
	}
}

func (r *PostgresBackupDestinationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*providerData)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T", req.ProviderData),
		)
		return
	}
	r.client = c
}

func (r *PostgresBackupDestinationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan PostgresBackupDestinationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	dest, err := r.set(ctx, &plan)
	if err != nil {
		resp.Diagnostics.AddError("Error creating backup destination", err.Error())
		return
	}
	mapBackupDestinationToState(dest, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *PostgresBackupDestinationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state PostgresBackupDestinationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	dest, err := r.client.GetBackupDestination(ctx, state.PostgresID.ValueString())
	if err != nil {
		if apiErr, ok := err.(*client.APIError); ok && apiErr.StatusCode == 404 {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading backup destination", err.Error())
		return
	}
	// secret_access_key is write-only (never returned) — keep the state value.
	mapBackupDestinationToState(dest, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *PostgresBackupDestinationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan PostgresBackupDestinationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	dest, err := r.set(ctx, &plan)
	if err != nil {
		resp.Diagnostics.AddError("Error updating backup destination", err.Error())
		return
	}
	mapBackupDestinationToState(dest, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *PostgresBackupDestinationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state PostgresBackupDestinationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteBackupDestination(ctx, state.PostgresID.ValueString()); err != nil {
		if apiErr, ok := err.(*client.APIError); ok && apiErr.StatusCode == 404 {
			return
		}
		resp.Diagnostics.AddError("Error deleting backup destination", err.Error())
	}
}

// set upserts the destination from the plan (shared by Create/Update). The
// secret_access_key from the plan is sent as-is (empty keeps the stored one); the
// API never returns it, so callers keep the plan value in state.
func (r *PostgresBackupDestinationResource) set(ctx context.Context, plan *PostgresBackupDestinationResourceModel) (*client.BackupDestination, error) {
	return r.client.SetBackupDestination(ctx, plan.PostgresID.ValueString(), client.SetBackupDestinationRequest{
		Provider:        plan.Provider.ValueString(),
		Bucket:          plan.Bucket.ValueString(),
		Region:          plan.Region.ValueString(),
		Prefix:          plan.Prefix.ValueString(),
		FlatLayout:      plan.FlatLayout.ValueBool(),
		RoleARN:         plan.RoleARN.ValueString(),
		WIFProvider:     plan.WIFProvider.ValueString(),
		ServiceAccount:  plan.ServiceAccount.ValueString(),
		Audience:        plan.Audience.ValueString(),
		Endpoint:        plan.Endpoint.ValueString(),
		AccessKeyID:     plan.AccessKeyID.ValueString(),
		SecretAccessKey: plan.SecretAccessKey.ValueString(),
		Schedule:        plan.Schedule.ValueString(),
	})
}

// mapBackupDestinationToState maps an API response to Terraform state. The write-only
// secret_access_key is left untouched (the API never echoes it back), so whatever the
// plan/state already holds is preserved.
func mapBackupDestinationToState(dest *client.BackupDestination, state *PostgresBackupDestinationResourceModel) {
	state.ID = state.PostgresID
	state.Provider = types.StringValue(dest.Provider)
	state.Bucket = types.StringValue(dest.Bucket)
	state.Region = optionalString(dest.Region)
	state.Prefix = optionalString(dest.Prefix)
	state.FlatLayout = types.BoolValue(dest.FlatLayout)
	state.RoleARN = optionalString(dest.RoleARN)
	state.WIFProvider = optionalString(dest.WIFProvider)
	state.ServiceAccount = optionalString(dest.ServiceAccount)
	state.Audience = optionalString(dest.Audience)
	state.Endpoint = optionalString(dest.Endpoint)
	state.AccessKeyID = optionalString(dest.AccessKeyID)
	state.Schedule = optionalString(dest.Schedule)
	state.Enabled = types.BoolValue(dest.Enabled)
	state.LastRunAt = types.StringValue(dest.LastRunAt)
	state.LastRunStatus = types.StringValue(dest.LastRunStatus)
	state.Subject = types.StringValue(dest.Subject)
	state.LastRestoredAt, state.LastRestoreAttemptAt, state.LastRestoreError = types.StringValue(""), types.StringValue(""), types.StringValue("")
	if r := dest.Restore; r != nil {
		state.LastRestoredAt = types.StringValue(r.LastRestoredAt)
		state.LastRestoreAttemptAt = types.StringValue(r.LastAttemptAt)
		state.LastRestoreError = types.StringValue(r.Error)
	}
}

// optionalString preserves null for an empty optional attribute, so an omitted
// field doesn't show a perpetual "" ⇄ null diff.
func optionalString(v string) types.String {
	if v == "" {
		return types.StringNull()
	}
	return types.StringValue(v)
}

// ImportState takes the instance id alone: a Postgres instance has at most one backup
// destination, and this resource's id is the instance's. secret_access_key is
// write-only and imports as null — the first apply re-sends the configured
// value, which the server accepts as a rotation of the stored one.
func (r *PostgresBackupDestinationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("postgres_id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

func (r *PostgresBackupDestinationResource) MoveState(context.Context) []resource.StateMover {
	return []resource.StateMover{rawStateMover(r, "fpcloud_database_backup_destination", func(int64) []func(map[string]json.RawMessage) error {
		return []func(map[string]json.RawMessage) error{renameAttribute("database_id", "postgres_id")}
	}), rawStateMover(r, "fpcloud_instance_backup_destination", func(int64) []func(map[string]json.RawMessage) error {
		return []func(map[string]json.RawMessage) error{renameAttribute("instance_id", "postgres_id")}
	})}
}
