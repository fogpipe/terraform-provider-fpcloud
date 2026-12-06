package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/fogpipe/cloud-cli/pkg/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                 = &DatabaseResource{}
	_ resource.ResourceWithConfigure    = &DatabaseResource{}
	_ resource.ResourceWithImportState  = &DatabaseResource{}
	_ resource.ResourceWithModifyPlan   = &DatabaseResource{}
	_ resource.ResourceWithUpgradeState = &DatabaseResource{}
)

// NewDatabaseResource returns a new database resource.
func NewDatabaseResource() resource.Resource {
	return &DatabaseResource{}
}

// DatabaseResource defines the resource implementation.
type DatabaseResource struct {
	client *providerData
}

// DatabaseBackupModel describes the backup configuration block.
type DatabaseBackupModel struct {
	Enabled   types.Bool   `tfsdk:"enabled"`
	Schedule  types.String `tfsdk:"schedule"`
	Retention types.String `tfsdk:"retention"`
}

// DatabaseResourceModel describes the resource data model.
type DatabaseResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Project     types.String `tfsdk:"project"`
	ProjectID   types.String `tfsdk:"project_id"`
	Name        types.String `tfsdk:"name"`
	DisplayName types.String `tfsdk:"display_name"`
	Engine      types.String `tfsdk:"engine"`
	Version     types.String `tfsdk:"version"`
	CPU         types.String `tfsdk:"cpu"`
	Memory      types.String `tfsdk:"memory"`
	Storage     types.String `tfsdk:"storage"`
	Instances   types.Int64  `tfsdk:"instances"`
	Pooler      types.Bool   `tfsdk:"pooler"`
	Extensions  types.Set    `tfsdk:"extensions"`
	Status      types.String `tfsdk:"status"`
	Host        types.String `tfsdk:"host"`
	ReadHost    types.String `tfsdk:"read_host"`
	PoolHost    types.String `tfsdk:"pool_host"`
	Secrets     types.Map    `tfsdk:"secrets"`
	Port        types.Int64  `tfsdk:"port"`
	// PasswordRotation is a value of the practitioner's choosing; changing it
	// is the request to rotate (fogpipe/cloud-workspace#297). The resource
	// carries no password (ADR-281): an app has it through the mounted owner
	// secret, and a person reads a live one with `fpcloud db connect`.
	PasswordRotation types.String         `tfsdk:"password_rotation"`
	CreatedAt        types.String         `tfsdk:"created_at"`
	Backup           *DatabaseBackupModel `tfsdk:"backup"`
}

func (r *DatabaseResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database"
}

func (r *DatabaseResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Fogpipe managed database.",
		Version:     1,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The unique identifier of the database.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project": schema.StringAttribute{
				Description: "The project, by name or id, this database belongs to. It records the " +
					"reference as written: another spelling of the same project changes nothing, and only " +
					"a different project forces a new database.",
				Required: true,
			},
			"project_id": schema.StringAttribute{
				Description: "The project's id. This is what a plan compares: the database is replaced " +
					"when it changes, never when `project` is merely spelled differently.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the database.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"display_name": schema.StringAttribute{
				Description: "Human-readable display name (mutable cosmetic label). Defaults to the name.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"engine": schema.StringAttribute{
				Description: "The database engine (e.g. postgres).",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("postgres"),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			// Left unset the server states the major, the same way the CLI and the
			// console do. A default pinned here overrode that silently, so a
			// database declared without a version was created on a major too old
			// for the extensions it might ask for (#883).
			"version": schema.StringAttribute{
				Description: "The database engine major version (e.g. \"18\"). Omit to take the platform's " +
					"current default. Mutable: raising it triggers an in-place major-version upgrade " +
					"(forward-only; the API rejects downgrades).",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			// cpu/memory/storage keep server-matching defaults so a database
			// declared without a size still plans as a size. All four are
			// echoed by the API, read from the live cluster, so a change made
			// outside Terraform shows up as drift on the next plan.
			"cpu": schema.StringAttribute{
				Description: "CPU request/limit (e.g. \"500m\", \"1\"). Mutable in place. Defaults to \"250m\".",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("250m"),
			},
			"memory": schema.StringAttribute{
				Description: "Memory request/limit (e.g. \"512Mi\", \"2Gi\"). Mutable in place. Defaults to \"512Mi\".",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("512Mi"),
			},
			"storage": schema.StringAttribute{
				Description: "Persistent volume size (e.g. \"10Gi\"). Mutable in place but grow-only — the API rejects " +
					"a shrink. Defaults to \"10Gi\".",
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString("10Gi"),
			},
			"instances": schema.Int64Attribute{
				Description: "Number of Postgres instances the platform runs this database as. " +
					"Read-only: replication across nodes is what the platform promises, not a size " +
					"the tenant buys (ADR-136). A client-side default here is what would delete a " +
					"replica on the next apply.",
				Computed: true,
			},
			"pooler": schema.BoolAttribute{
				Description: "Whether a PgBouncer connection pooler is provisioned. It is reached at an address of its own, which `fpcloud db get` shows as the pool address; never build it from `host`. Mutable in place.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"extensions": schema.SetAttribute{
				Description: "Curated Postgres extensions installed in the database. The platform installs them, " +
					"because an untrusted extension needs superuser to install and a managed database hands out none. " +
					"An entry is `name` or `name:schema` — the schema its objects live in, created if absent, for a dump that references them by qualified name. " +
					"Needs Postgres 18 or later. Mutable in place; adding or removing one restarts the database. " +
					"Removing one UNINSTALLS it — the platform runs the `drop extension` you cannot, which takes the " +
					"schema, types and tables the extension created with it, and the apply is refused when objects of " +
					"yours still depend on it.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},
			"status": schema.StringAttribute{
				Description: "Where the database stands: `provisioning` until it is ready for the first time, " +
					"`running`, `degraded` when the platform has not been managing it for longer than a " +
					"switchover or a restart takes (it may still be serving; `fpcloud db get` says why), " +
					"`unknown` when its state could not be read just now, `deleting`.",
				Computed: true,
			},
			"host": schema.StringAttribute{
				Description: "Cluster-internal hostname of the database's primary. Not reachable from " +
					"outside the cluster — an app in the same project references `secrets[\"url\"]`, and " +
					"`fpcloud db connect` tunnels in from a workstation.",
				Computed: true,
			},
			"read_host": schema.StringAttribute{
				Description: "Cluster-internal hostname of the database's REPLICA, an address of the database's own, on the same `port` and with the same credential — a replica is not a second identity. Every managed database has one, because every one is two instances. **Reads here can be stale**: replication is asynchronous, so a read-your-own-write can miss; send anything that must see everything committed so far to `host`. Empty when the platform cannot derive a replica endpoint for the database, which means there is none — never fall back to `host` under this name.",
				Computed:    true,
			},
			"pool_host": schema.StringAttribute{
				Description: "Cluster-internal hostname of the database's pooler, PgBouncer in front of the primary, an address of the database's own, on the same `port` and with the same credential. Empty while `pooler` is false. It pools per transaction, so a session that needs prepared statements, LISTEN or an advisory lock connects to `host`.",
				Computed:    true,
			},
			"port": schema.Int64Attribute{
				Description: "The database port.",
				Computed:    true,
			},
			"secrets": schema.MapAttribute{
				ElementType: types.StringType,
				Description: "Names of the project secrets holding this database's credential, by part: " +
					"`url` is `<name>-owner`, the owner connection URL; `password` is `<name>-owner-password`. " +
					"Created with the database, rewritten together by a rotation. Reference one from the app's " +
					"env (fpcloud_app's `secret_env`, `DATABASE_URL = { secret = fpcloud_database.x.secrets[\"url\"] }`) " +
					"to hand the app the database. The read replica is the same credential at `read_host`.",
				Computed: true,
			},
			"password_rotation": schema.StringAttribute{
				Description: "Change this value to rotate the database password — any string of your choosing, " +
					"a date or a counter. The platform issues a new password, waits for the database to accept it, " +
					"and rolls every app referencing `secrets[\"url\"]` or `secrets[\"password\"]` onto it; the old one stops authenticating new " +
					"connections. The resource carries no password: an app has it through the referenced secret, and " +
					"`fpcloud db connect` reads a live credential.",
				Optional: true,
			},
			"created_at": schema.StringAttribute{
				Description: "The time the database was created.",
				Computed:    true,
			},
			"backup": schema.SingleNestedAttribute{
				Description: "Backup configuration for the database.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						Description: "Whether scheduled backups are enabled.",
						Optional:    true,
						Computed:    true,
						Default:     booldefault.StaticBool(true),
					},
					"schedule": schema.StringAttribute{
						Description: "5-field cron schedule for automated backups, in UTC. Left out, the platform's default (a weekly full copy) is read back.",
						Optional:    true,
						Computed:    true,
					},
					"retention": schema.StringAttribute{
						Description: "How far back a restore can reach, a count and a unit (30d, 4w, 6m). Left out, the platform's default is read back.",
						Optional:    true,
						Computed:    true,
					},
				},
			},
		},
	}
}

func (r *DatabaseResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *DatabaseResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan DatabaseResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	inProject := r.client.createProjectID(ctx, plan.Project, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// cpu/memory/storage/pooler are accepted by CreateDatabase; the server applies
	// its defaults for any left unset.
	apiReq := client.CreateDatabaseRequest{
		Name:        plan.Name.ValueString(),
		DisplayName: plan.DisplayName.ValueString(),
		Engine:      plan.Engine.ValueString(),
		Version:     plan.Version.ValueString(),
		CPU:         plan.CPU.ValueString(),
		Memory:      plan.Memory.ValueString(),
		Storage:     plan.Storage.ValueString(),
		Pooler:      plan.Pooler.ValueBool(),
		Extensions:  extensionNames(plan.Extensions),
	}
	db, err := createWaitingForName(ctx, "DATABASE_TEARING_DOWN", func(ctx context.Context) (*client.Database, error) {
		return r.client.CreateDatabase(ctx, inProject, apiReq)
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating database", err.Error())
		return
	}

	// A dependent resource is entitled to a database it can use, and depends_on
	// is satisfied by this create returning — so it returns when the database is
	// running, not when its row exists. Waiting here is what makes an app's first
	// migration meet its declared extensions rather than a permission error
	// (fogpipe/cloud-workspace#219).
	if ready, werr := awaitDatabaseRunning(ctx, r.client.Client, db.ID); werr != nil {
		resp.Diagnostics.AddError("Error waiting for the database", werr.Error())
		return
	} else if ready != nil {
		db = ready
	}

	mapDatabaseToState(db, &plan)

	// Configure backup if specified.
	if plan.Backup != nil && plan.Backup.Enabled.ValueBool() {
		err := r.client.UpdateBackupConfig(ctx, db.ID, backupConfigChange(plan.Backup))
		if err != nil {
			resp.Diagnostics.AddWarning("Error configuring backup", err.Error())
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *DatabaseResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state DatabaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	db, err := r.client.GetDatabase(ctx, state.ID.ValueString())
	if err != nil {
		// If the resource is not found, remove it from state.
		if apiErr, ok := err.(*client.APIError); ok && apiErr.StatusCode == 404 {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading database", err.Error())
		return
	}
	// A database whose delete has been accepted is gone too: it is out of
	// every list and refuses writes, and nothing brings it back. A plan then
	// creates it again, and that create waits for the name
	// (createWaitingForName).
	if db.Status == "deleting" {
		resp.State.RemoveResource(ctx)
		return
	}

	mapDatabaseToState(db, &state)

	// Read backup config if the backup block is set in state.
	if state.Backup != nil {
		backupConfig, err := r.client.GetBackupConfig(ctx, state.ID.ValueString())
		if err == nil {
			state.Backup = &DatabaseBackupModel{
				Enabled:   types.BoolValue(backupConfig.Enabled),
				Schedule:  types.StringValue(backupConfig.Schedule),
				Retention: types.StringValue(backupConfig.Retention),
			}
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// ModifyPlan decides whether a changed `project` is a different project; see
// referenceKind.plan.
func (r *DatabaseResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	planReferences(ctx, r.client, req, resp, projectReference)
}

func (r *DatabaseResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if respellInPlace(ctx, req, resp, projectReference) {
		return
	}
	var plan, state DatabaseResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Reconcile the mutable spec via PATCH /databases/{id} with the whole
	// desired spec (databaseUpdateReq). version is always sent and is
	// forward-only server-side, so an unchanged value is accepted.
	db, err := r.client.UpdateDatabase(ctx, state.ID.ValueString(), databaseUpdateReq(&plan))
	if err != nil {
		resp.Diagnostics.AddError("Error updating database", err.Error())
		return
	}
	mapDatabaseToState(db, &plan)

	// A changed rotation value is the request to rotate (#297): the platform
	// issues the new password, waits for the role to carry it and rolls every
	// app referencing the owner secret before answering. Nothing of it reaches
	// state: the resource carries no password (ADR-281), and the answer is the
	// database as a read returns it.
	if rotationRequested(state.PasswordRotation, plan.PasswordRotation) {
		rotated, err := r.client.RotateDatabasePassword(ctx, state.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error rotating database password", err.Error())
			return
		}
		mapDatabaseToState(rotated, &plan)
	}

	// Reconcile backup config toward the desired state (idempotent).
	if plan.Backup != nil {
		if err := r.client.UpdateBackupConfig(ctx, state.ID.ValueString(), backupConfigChange(plan.Backup)); err != nil {
			resp.Diagnostics.AddWarning("Error updating backup configuration", err.Error())
		}
	} else if state.Backup != nil {
		disabled := false
		if err := r.client.UpdateBackupConfig(ctx, state.ID.ValueString(), client.UpdateBackupConfigRequest{Enabled: &disabled}); err != nil {
			resp.Diagnostics.AddWarning("Error disabling backup configuration", err.Error())
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// backupConfigChange sends what the practitioner wrote and nothing else: a
// schedule or retention left out of the block is unknown at plan time, stays
// off the wire so the platform keeps or defaults it, and is read back into
// state by Read.
func backupConfigChange(backup *DatabaseBackupModel) client.UpdateBackupConfigRequest {
	enabled := backup.Enabled.ValueBool()
	req := client.UpdateBackupConfigRequest{Enabled: &enabled}
	if !backup.Schedule.IsUnknown() && !backup.Schedule.IsNull() {
		schedule := backup.Schedule.ValueString()
		req.Schedule = &schedule
	}
	if !backup.Retention.IsUnknown() && !backup.Retention.IsNull() {
		retention := backup.Retention.ValueString()
		req.Retention = &retention
	}
	return req
}

// rotationRequested reports whether the practitioner changed password_rotation
// to a value. Adding the attribute counts — that is how the first rotation is
// asked for — and removing it does not: an absent request is not a request.
func rotationRequested(prev, next types.String) bool {
	if next.IsNull() || next.IsUnknown() || next.ValueString() == "" {
		return false
	}
	return prev.IsNull() || prev.ValueString() != next.ValueString()
}

// ImportState imports a database by its id. Read rebuilds everything from the
// API: the resource carries no credential (ADR-281), so an import is whole.
func (r *DatabaseResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *DatabaseResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state DatabaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if _, err := r.client.DeleteDatabase(ctx, state.ID.ValueString()); err != nil {
		// Ignore 404 — already deleted.
		if apiErr, ok := err.(*client.APIError); ok && apiErr.StatusCode == 404 {
			return
		}
		resp.Diagnostics.AddError("Error deleting database", err.Error())
		return
	}

	// The API accepts the deletion and tears the database down behind it, and
	// from that moment the database is out of every list and refuses writes,
	// so it is gone as far as this configuration can tell. The teardown still
	// holds the name until every instance has stopped; a create under it waits
	// for that (createWaitingForName), so a destroy does not have to.
}

// databaseUpdateReq builds the full PATCH body from the planned model. The API
// accepts a partial patch and leaves out what a patch omits, but Terraform's
// job is to assert the whole desired spec, so every field the plan knows is
// sent — which is all of them, since each is Optional+Computed with a default.
func databaseUpdateReq(plan *DatabaseResourceModel) client.UpdateDatabaseRequest {
	pooler := plan.Pooler.ValueBool()
	req := client.UpdateDatabaseRequest{
		DisplayName: plan.DisplayName.ValueString(),
		CPU:         plan.CPU.ValueString(),
		Memory:      plan.Memory.ValueString(),
		Storage:     plan.Storage.ValueString(),
		Version:     plan.Version.ValueString(),
		Pooler:      &pooler,
	}
	// Unknown means the config says nothing and there is no prior state to keep,
	// which is the one case the API must be left to decide.
	if !plan.Extensions.IsUnknown() {
		names := extensionNames(plan.Extensions)
		req.Extensions = &names
	}
	return req
}

// extensionNames reads a set attribute into the client's plain string slice. A
// null or unknown set is no extensions, never a nil the API would read as "leave
// them alone" — the configuration is the desired state.
func extensionNames(set types.Set) []string {
	names := []string{}
	for _, v := range set.Elements() {
		if s, ok := v.(types.String); ok && !s.IsNull() {
			names = append(names, s.ValueString())
		}
	}
	return names
}

// extensionSet renders the API's extension list back into a set attribute.
func extensionSet(names []string) types.Set {
	elems := make([]attr.Value, 0, len(names))
	for _, name := range names {
		elems = append(elems, types.StringValue(name))
	}
	set, diags := types.SetValue(types.StringType, elems)
	if diags.HasError() {
		return types.SetNull(types.StringType)
	}
	return set
}

// mapDatabaseToState maps an API Database response to the Terraform state model.
func mapDatabaseToState(db *client.Database, state *DatabaseResourceModel) {
	state.ID = types.StringValue(db.ID)
	setProjectReference(&state.Project, &state.ProjectID, db.ProjectID)
	state.Name = types.StringValue(db.Name)
	state.DisplayName = types.StringValue(db.DisplayName)
	state.Engine = types.StringValue(db.Engine)
	state.Version = types.StringValue(db.Version)
	state.Pooler = types.BoolValue(db.Pooler)
	state.Extensions = extensionSet(db.Extensions)
	state.Status = types.StringValue(db.Status)
	state.CreatedAt = types.StringValue(db.CreatedAt.Format("2006-01-02T15:04:05Z07:00"))
	// The size comes back from the live cluster, so it is the one thing that
	// can report a change made outside Terraform. A response that omits it
	// means the cluster could not be read, not that the database has no size —
	// keep what we knew rather than planning a resize off a blank.
	if db.CPU != "" {
		state.CPU = types.StringValue(db.CPU)
	}
	if db.Memory != "" {
		state.Memory = types.StringValue(db.Memory)
	}
	if db.Storage != "" {
		state.Storage = types.StringValue(db.Storage)
	}
	if db.Instances > 0 {
		state.Instances = types.Int64Value(db.Instances)
	}

	// Read the address straight off the API response. This used to parse a
	// `connection_string` field that the API has never emitted, so host, port and
	// username silently resolved to "" on every read.
	state.Host = types.StringValue(db.Host)
	// Empty means the database has no derivable replica endpoint, and is carried
	// through as empty rather than falling back to Host: a config wiring this into
	// an app would otherwise send stale-tolerant reads to the primary while the
	// attribute claimed a replica served them (fogpipe/cloud-workspace#862).
	state.ReadHost = types.StringValue(db.ReadHost)
	state.PoolHost = types.StringValue(db.PoolHost)
	state.Secrets, _ = types.MapValueFrom(context.Background(), types.StringType, orEmptyMap(db.Secrets))
	state.Port = types.Int64Value(int64(db.Port))
}

// UpgradeState moves a state written against schema version 0, which held the
// project in `project_id` as the id the API answered, to `project`, as
// written, beside the computed `project_id`.
func (r *DatabaseResource) UpgradeState(context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: rawStateUpgrader(r, "database", moveReference("project_id", projectReference)),
	}
}

// awaitDatabaseRunning blocks until the database leaves provisioning. A
// database is not running until the operator has installed every extension it
// declares (ADR-072), so this is also the wait for those.
func awaitDatabaseRunning(ctx context.Context, c *client.Client, id string) (*client.Database, error) {
	deadline := time.Now().Add(20 * time.Minute)
	for {
		db, err := c.GetDatabase(ctx, id)
		if err != nil {
			return nil, err
		}
		switch db.Status {
		// Unknown is a read that could not ask, which is not an arrival.
		case "provisioning", "unknown", "":
		case "deleting":
			return nil, fmt.Errorf("the database was deleted while it was being created; `fpcloud db get %s` has its state", id)
		default:
			return db, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("timed out waiting for the database to finish provisioning; `fpcloud db get %s` has its state", id)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
}
