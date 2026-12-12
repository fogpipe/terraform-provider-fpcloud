package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/fogpipe/cloud-cli/pkg/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ resource.Resource                = &AppResource{}
	_ resource.ResourceWithImportState = &AppResource{}
	_ resource.ResourceWithModifyPlan  = &AppResource{}
)

// AppResource defines the resource implementation.
type AppResource struct {
	client *providerData
}

// AppResourceModel describes the resource data model.
type AppResourceModel struct {
	ID                types.String `tfsdk:"id"`
	Project           types.String `tfsdk:"project"`
	ProjectID         types.String `tfsdk:"project_id"`
	Name              types.String `tfsdk:"name"`
	DisplayName       types.String `tfsdk:"display_name"`
	URLSlug           types.String `tfsdk:"url_slug"`
	Image             types.String `tfsdk:"image"`
	Release           types.String `tfsdk:"release"`
	Command           types.List   `tfsdk:"command"`
	Args              types.List   `tfsdk:"args"`
	ReleaseCommand    types.List   `tfsdk:"release_command"`
	WaitForRollout    types.Bool   `tfsdk:"wait_for_rollout"`
	VolumeMounts      types.List   `tfsdk:"volume_mounts"`
	SecurityContext   types.Object `tfsdk:"security_context"`
	Port              types.Int64  `tfsdk:"port"`
	Ingress           types.String `tfsdk:"ingress"`
	Type              types.String `tfsdk:"type"`
	ServiceAccount    types.String `tfsdk:"service_account"`
	IdentityTokenFile types.String `tfsdk:"identity_token_file"`
	IdentitySubject   types.String `tfsdk:"identity_subject"`
	IdentityAudiences types.List   `tfsdk:"identity_audiences"`
	Env               types.Map    `tfsdk:"env"`
	SecretEnv         types.Map    `tfsdk:"secret_env"`
	MinScale          types.Int64  `tfsdk:"min_scale"`
	MaxScale          types.Int64  `tfsdk:"max_scale"`
	CPULimit          types.String `tfsdk:"cpu_limit"`
	MemoryLimit       types.String `tfsdk:"memory_limit"`
	Probes            types.Object `tfsdk:"probes"`
	AdoptExisting     types.Bool   `tfsdk:"adopt_existing"`
	Routes            types.List   `tfsdk:"routes"`
	Firewall          types.String `tfsdk:"firewall"`
	FirewallID        types.String `tfsdk:"firewall_id"`
	Status            types.String `tfsdk:"status"`
	URL               types.String `tfsdk:"url"`
	CreatedAt         types.String `tfsdk:"created_at"`
	UpdatedAt         types.String `tfsdk:"updated_at"`
}

// RouteModel describes a per-path visibility carve-out in Terraform state.
type RouteModel struct {
	Path       types.String `tfsdk:"path"`
	Visibility types.String `tfsdk:"visibility"`
}

// VolumeMountModel describes a scratch directory in Terraform state. EmptyDir
// is the only kind and carries no settings, so it is an object with no
// attributes, written `empty_dir = {}`.
type VolumeMountModel struct {
	MountPath types.String `tfsdk:"mount_path"`
	EmptyDir  types.Object `tfsdk:"empty_dir"`
}

// ProbeOverridesModel describes the probes block in state. A null probe here
// takes its default, so declaring one never means restating the other two.
type ProbeOverridesModel struct {
	Liveness  types.Object `tfsdk:"liveness"`
	Readiness types.Object `tfsdk:"readiness"`
	Startup   types.Object `tfsdk:"startup"`
}

// ProbeSpecModel is one probe's path and timing in state. Every attribute is
// independently optional — a null one takes that probe's default.
type ProbeSpecModel struct {
	Path                types.String `tfsdk:"path"`
	InitialDelaySeconds types.Int64  `tfsdk:"initial_delay_seconds"`
	PeriodSeconds       types.Int64  `tfsdk:"period_seconds"`
	TimeoutSeconds      types.Int64  `tfsdk:"timeout_seconds"`
	FailureThreshold    types.Int64  `tfsdk:"failure_threshold"`
	SuccessThreshold    types.Int64  `tfsdk:"success_threshold"`
}

// SecurityContextModel describes the pod/container hardening block in state.
type SecurityContextModel struct {
	RunAsUser              types.Int64 `tfsdk:"run_as_user"`
	RunAsGroup             types.Int64 `tfsdk:"run_as_group"`
	FSGroup                types.Int64 `tfsdk:"fs_group"`
	RunAsNonRoot           types.Bool  `tfsdk:"run_as_non_root"`
	ReadOnlyRootFilesystem types.Bool  `tfsdk:"read_only_root_filesystem"`
}

// NewAppResource returns a new app resource.
func NewAppResource() resource.Resource {
	return &AppResource{}
}

func (r *AppResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_app"
}

func (r *AppResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Fogpipe application.",
		Version:     4,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "App ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project": schema.StringAttribute{
				Description: "The project, by name or id, this app belongs to. It records the reference " +
					"as written: another spelling of the same project changes nothing, and only a different " +
					"project forces a new app.",
				Required: true,
			},
			"project_id": schema.StringAttribute{
				Description: "The project's id. This is what a plan compares: the app is replaced when it " +
					"changes, never when `project` is merely spelled differently.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "App name. Doubles as the frozen resource identity (namespace object names, " +
					"registry path), so changing it forces a new app.",
				Required: true,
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
			"url_slug": schema.StringAttribute{
				Description: "Optional vanity host override: sets the app's public host to " +
					"'<url_slug>.app.<platform_domain>'. When empty, the host is derived from the app/" +
					"project/org names. Globally unique, a DNS-1123 label. Set to an " +
					"empty string to clear it back to the derived host.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"image": schema.StringAttribute{
				Description: "Container image to deploy.",
				Required:    true,
			},
			"release": schema.StringAttribute{
				Description: "The name of the revision the image is deployed as, which a rollback aims at. " +
					"Left out, the platform derives it from the image's tag (web:v1.2.3 is v1.2.3; a tag that " +
					"repeats on another build gets the build's short digest after it) and it is read back here.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					releaseFollowsImage{},
				},
			},
			"command": schema.ListAttribute{
				Description: "Container entrypoint override (ENTRYPOINT). Read back from the API, so a " +
					"change made outside Terraform shows as drift.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"args": schema.ListAttribute{
				Description: "Container arguments (CMD/args). Read back from the API, so a change made " +
					"outside Terraform shows as drift.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"release_command": schema.ListAttribute{
				Description: "Command run once per deploy — from the exact image being deployed, with the " +
					"app's env/secrets — before the new version goes live; a failure aborts the deploy " +
					"(e.g. DB migrations). A single element containing spaces runs via 'sh -c'; use " +
					"multiple elements for exec form. Changed alongside the image, it is sent as part " +
					"of that deploy and gates it, so the apply that introduces a migration is the apply " +
					"that runs it. Read back from the API, so a change made outside Terraform shows as " +
					"drift.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"wait_for_rollout": schema.BoolAttribute{
				Description: "Wait for each deploy's rollout to end, and fail the apply if it fails. " +
					"Defaults to true, so whatever the same apply does next runs against the new " +
					"version. Set it to false to end the apply once the deploy is accepted and any " +
					"release command has passed, with the previous version serving until the rollout " +
					"ends. A setting of this provider, never sent to the API.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
			"volume_mounts": schema.ListNestedAttribute{
				Description: "Writable scratch directories: each is empty when a pod starts, on the node's disk, " +
					"at most 1 GiB (a pod that writes more is evicted and restarted). A read-only root filesystem " +
					"needs one wherever the image writes. Changing the set rolls the app in place. A file the app " +
					"reads is a `secret_env` entry with a `path`, not a mount.",
				Optional: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"mount_path": schema.StringAttribute{
							Description: "Absolute container path. Not `/`, `/etc` or `/usr` themselves, nothing under " +
								"`/dev`, `/proc`, `/sys` or a directory the platform mounts, and not a secret file's path.",
							Required: true,
						},
						"empty_dir": schema.SingleNestedAttribute{
							Description: "Marks the mount as a scratch directory, the only kind. Written `empty_dir = {}`.",
							Required:    true,
							Attributes:  map[string]schema.Attribute{},
						},
					},
				},
			},
			"security_context": schema.SingleNestedAttribute{
				Description: "Opt-in pod/container hardening. When set, the container is locked to the " +
					"PSS-restricted baseline (drop ALL capabilities, no privilege escalation, RuntimeDefault " +
					"seccomp) plus the run-as identity below. Updated in place: removing the block clears it, " +
					"which is how an app that once needed root returns to the platform default.",
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"run_as_user": schema.Int64Attribute{
						Description: "UID to run the container process as.",
						Optional:    true,
					},
					"run_as_group": schema.Int64Attribute{
						Description: "GID to run the container process as.",
						Optional:    true,
					},
					"fs_group": schema.Int64Attribute{
						Description: "Supplemental group applied to mounted volumes.",
						Optional:    true,
					},
					"run_as_non_root": schema.BoolAttribute{
						Description: "Require the container to run as a non-root user. Defaults to false.",
						Optional:    true,
						Computed:    true,
						Default:     booldefault.StaticBool(false),
					},
					"read_only_root_filesystem": schema.BoolAttribute{
						Description: "Mount the container root filesystem read-only. Defaults to false.",
						Optional:    true,
						Computed:    true,
						Default:     booldefault.StaticBool(false),
					},
				},
			},
			"port": schema.Int64Attribute{
				// No provider-side default: the API decides, because the default
				// depends on `type` — 8080 for a web app, none at all for a
				// worker, which has no port and refuses one. A static default
				// here would send 8080 for every unconfigured worker and turn a
				// valid config into an error.
				Description: "Container port. Defaults to 8080 on a web app; not valid on a worker.",
				Optional:    true,
				Computed:    true,
			},
			"ingress": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("internal"),
				Description: "Ingress setting: 'all' for public access, 'internal' for project-only (default)",
			},
			"type": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("web"),
				Description: "Process type: 'web' (default) serves HTTP behind a Service, or 'worker' — a long-running process with no port, Service, ingress, URL or health checks. A worker is always-on only. Changing this replaces the app: it decides whether the app has an address at all.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"service_account": schema.StringAttribute{
				Computed:    true,
				Description: "The app's own identity: the email of the service account created with the app and deleted with it. Grant it roles and resource access with fpcloud_iam_binding; it holds nothing until granted.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"identity_token_file": schema.StringAttribute{
				Computed:    true,
				Description: "Where each of the app's pods finds the token proving it is that service account, named in the pod by FPCLOUD_IDENTITY_TOKEN_FILE. The Fogpipe API exchanges it for a short-lived credential; the Go client and fpcloud do so on their own.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"identity_subject": schema.StringAttribute{
				Computed:    true,
				Description: "The subject of every workload identity token the app's pods are minted, as a third party that trusts the platform's workload issuer should match it exactly. Made of ids that never change, so it survives a rename of the app, its project or its organization.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"identity_audiences": schema.ListAttribute{
				Description: "The parties the app's pods may ask a workload identity token for, exactly as each names itself (for the Claude API, https://api.anthropic.com). At most five. Empty or left out, no token is minted for any party. Read back from the API, so a change made outside Terraform shows as drift.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"env": schema.MapAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Environment variables (plaintext). Set as part of the create, so a release " +
					"command on a new app reads them on its first run.",
			},
			"secret_env": schema.MapNestedAttribute{
				Optional: true,
				Description: "Environment variables that reference a secret (a project secret by name, an organization secret as `org/<name>`), keyed by variable " +
					"(ADR-284 §7). The variable holds the secret's value; with `path`, the file at that " +
					"path holds the value and the variable holds the path. Referencing a database's owner " +
					"`secrets[\"url\"]` is how the app is handed that database, a bucket's `secrets[\"access_key_id\"]` and `secrets[\"secret_access_key\"]` how it is handed " +
					"the bucket: the grant to the app's identity is written with the reference when you may " +
					"make it, and the write is refused naming the grant when you may not. Set as part of the " +
					"create, so a release command that reads one is not gated before it arrives.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"secret": schema.StringAttribute{
							Required:    true,
							Description: "The secret's name in the project (fpcloud_secret.name, fpcloud_database.secret, fpcloud_bucket.secret), or `org/<name>` for an organization secret.",
						},
						"path": schema.StringAttribute{
							Optional:    true,
							Description: "Deliver the value as a file at this absolute path in the container; the variable then holds the path.",
						},
					},
				},
			},
			"min_scale": schema.Int64Attribute{
				Description: "Fewest instances the app runs. Defaults to 1. Equal to max_scale is a fixed size; below it, the app grows on CPU load between the two. 0 lets a web app with public ingress sleep 15 minutes after its last request, or a few minutes after a deploy nobody calls, and wake on the next request in about two seconds.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(1),
			},
			"max_scale": schema.Int64Attribute{
				Description: "Most instances the app grows to, at most 10. Defaults to 1, a fixed size of one.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(1),
			},
			"cpu_limit": schema.StringAttribute{
				Description: "CPU limit (e.g. 500m). Defaults to 500m.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("500m"),
			},
			"memory_limit": schema.StringAttribute{
				Description: "Memory limit (e.g. 512Mi). Defaults to 512Mi.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("512Mi"),
			},
			"probes": schema.SingleNestedAttribute{
				Description: "Liveness, readiness and startup, each declared on its own. Without one, " +
					"traffic reaches a pod once its port accepts a connection and nothing restarts a pod " +
					"that hangs. A probe requests its path; without a path readiness connects to the port " +
					"and liveness and startup are off. Startup and readiness run on a check every 10s with " +
					"a 5s timeout and 3 failures; liveness runs on its own, a check every 60s with a 5s " +
					"timeout and a restart after 5 failures in a row, so a stall shorter than about five " +
					"minutes only takes the pod out of the load balancer. Point liveness at a cheap path " +
					"that touches no downstream and readiness at the one that does, and a dependency " +
					"outage never restarts the pod. Any timing left unset keeps that probe's default, so " +
					"setting a path never means restating the timing. Not valid on a worker.",
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"liveness": probeSchema("Restarts the pod when it fails. Kubernetes holds it off until the startup probe first succeeds.",
						"Without a path there is no liveness probe. Unset timing is liveness's own: period_seconds 60, timeout_seconds 5, failure_threshold 5."),
					"readiness": probeSchema("Decides whether traffic reaches the pod. Failing it only pulls the pod out of the Service until it recovers.",
						"Without a path it connects to the port. Unset timing is period_seconds 10, timeout_seconds 5, failure_threshold 3."),
					"startup": probeSchema("Gates the other two until the app has booted. Raise failure_threshold for a slow start rather than delaying liveness.",
						"Without a path there is no startup probe. Unset timing is period_seconds 10, timeout_seconds 5, failure_threshold 3."),
				},
			},
			"adopt_existing": schema.BoolAttribute{
				Description: "When true, if an app with this name already exists in the project, adopt it " +
					"into Terraform state on create instead of failing with a 409 conflict. Defaults to " +
					"false, so create never silently takes ownership of an app it did not create. The " +
					"adopted app is brought to the configuration as an update would; `type`, `port` and " +
					"`ingress` are set only at create, so an existing app differing in one is refused " +
					"naming it.",
				Optional: true,
			},
			"routes": schema.ListNestedAttribute{
				Description: "Per-path visibility carve-outs. A route marked internal is withheld from the " +
					"external ingress — on the app's own URL and on every custom domain attached to it — " +
					"while staying reachable at the app's in-cluster address, so a scheduled job calling it " +
					"keeps working. External requests are refused at the edge. Matching is by path prefix on " +
					"segment boundaries ('/internal/' covers '/internal/sync' but not '/internalx'). " +
					"Always-on apps with ingress = \"all\" only.",
				Optional: true,
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"path": schema.StringAttribute{
							Description: "Path prefix to carve out, e.g. '/internal/'. Must start with '/'; '/' alone is rejected (use ingress = \"internal\" to make every path cluster-only).",
							Optional:    true,
							Computed:    true,
						},
						"visibility": schema.StringAttribute{
							Description: "'internal' (not externally routable) or 'public'. Defaults to 'internal'.",
							Optional:    true,
							Computed:    true,
						},
					},
				},
			},
			"firewall": schema.StringAttribute{
				Description: "The fpcloud_firewall attached to the app, by name or id, from the same project. It " +
					"records the reference as written: another spelling of the attached firewall attaches " +
					"nothing. It applies to every host the edge serves for the app, custom domains included, " +
					"and to nothing that does not cross the edge: calls from other apps inside the platform " +
					"are not filtered. " +
					"Setting, changing or removing it waits until the edge enforces the result. An app created " +
					"with it set is created with the firewall attached, so it is never served without it; " +
					"added to an app that exists, the app stays open until the edge has taken it. Leave it " +
					"out for no firewall.",
				Optional: true,
			},
			"firewall_id": schema.StringAttribute{
				Description: "The id of the firewall `firewall` names, null when none is attached. This is " +
					"what a plan compares: a firewall is attached when it changes, never when `firewall` is " +
					"merely spelled differently.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"status": schema.StringAttribute{
				Description: "Current status of the app.",
				Computed:    true,
			},
			"url": schema.StringAttribute{
				Description: "URL where the app is accessible: the platform host while it is served, or the oldest active custom domain once one exists — an active domain replaces the platform host (ADR-130), so this changes when a domain activates or is removed.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "Timestamp when the app was created.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "Timestamp when the app was last updated.",
				Computed:    true,
			},
		},
	}
}

func (r *AppResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*providerData)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *providerData, got: %T.", req.ProviderData),
		)
		return
	}
	r.client = c
}

func (r *AppResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan AppResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	inProject := r.client.createProjectID(ctx, plan.Project, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// env and secret_env ride the create request (ADR-112): an app created
	// with a release command is gated on it before it serves, so config written
	// after the create call arrives after the migration that reads it has
	// already run.
	var envMap map[string]string

	if !plan.Env.IsNull() && !plan.Env.IsUnknown() {
		resp.Diagnostics.Append(plan.Env.ElementsAs(ctx, &envMap, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	secretEnv := secretEnvFromModel(ctx, plan.SecretEnv, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	command := stringListToSlice(ctx, plan.Command, &resp.Diagnostics)
	args := stringListToSlice(ctx, plan.Args, &resp.Diagnostics)
	releaseCommand := stringListToSlice(ctx, plan.ReleaseCommand, &resp.Diagnostics)
	volumeMounts := volumeMountsFromModel(ctx, plan.VolumeMounts, &resp.Diagnostics)
	securityContext := securityContextFromModel(ctx, plan.SecurityContext, &resp.Diagnostics)
	routes := routesFromModel(ctx, plan.Routes, &resp.Diagnostics)
	probes := probesFromModel(ctx, plan.Probes, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq := client.CreateAppRequest{
		Name:            plan.Name.ValueString(),
		DisplayName:     plan.DisplayName.ValueString(),
		URLSlug:         plan.URLSlug.ValueString(),
		Image:           plan.Image.ValueString(),
		Release:         plan.Release.ValueString(),
		Command:         command,
		Args:            args,
		ReleaseCommand:  releaseCommand,
		VolumeMounts:    volumeMounts,
		SecurityContext: securityContext,
		Port:            int(plan.Port.ValueInt64()),
		Ingress:         plan.Ingress.ValueString(),
		Routes:          routes,
		Type:            plan.Type.ValueString(),
		Probes:          probes,
		EnvVars:         envMap,
		SecretEnv:       secretEnv,
		// Attached in the create itself: an attach sent after it leaves the
		// app served without its firewall until the edge has taken it.
		Firewall: plan.Firewall.ValueString(),
	}
	minScale, maxScale := int32(plan.MinScale.ValueInt64()), int32(plan.MaxScale.ValueInt64())
	createReq.MinScale, createReq.MaxScale = &minScale, &maxScale
	// The limits ride on the create too, so an app is born at the size the
	// plan declares and never spends a rollout at the platform's default.
	createReq.CPULimit, createReq.MemoryLimit = plan.CPULimit.ValueString(), plan.MemoryLimit.ValueString()

	app, err := r.client.CreateApp(ctx, inProject, createReq)
	if err != nil {
		if isAlreadyExists(err) && plan.AdoptExisting.ValueBool() {
			existing, ferr := r.findAppByName(ctx, inProject, plan.Name.ValueString())
			if ferr != nil {
				resp.Diagnostics.AddError(
					"Error adopting existing app",
					adoptErrorDetail("app", plan.Name.ValueString(), ferr),
				)
				return
			}
			r.adopt(ctx, &plan, existing, resp)
			return
		}
		resp.Diagnostics.AddError("Error creating app", err.Error())
		return
	}

	// The app exists from here on, whatever the steps below report. Record it
	// now, so a failure further down — the release gate, a binding, a scale —
	// leaves a tainted resource Terraform replaces on the next apply,
	// not an app it knows nothing about and collides with on the name
	// (fogpipe/cloud-workspace#224). The framework hands back the plan when
	// Create returns early, and the plan's id is unknown, which is saved as
	// null: a record that names nothing to destroy.
	// Read what the plan asks for first: recording the app overwrites the
	// attribute with what the create answered.
	firewall := plan.Firewall.ValueString()
	var audiences []string
	if !plan.IdentityAudiences.IsNull() && !plan.IdentityAudiences.IsUnknown() {
		resp.Diagnostics.Append(plan.IdentityAudiences.ElementsAs(ctx, &audiences, false)...)
	}
	// The firewall rode on the create, so the app is never served without
	// it. What that warned about is on the create's answer alone; whether the
	// edge enforces the firewall is read once the rollout has given it routes
	// to enforce it on.
	if app.Firewall != nil {
		warnFindings(path.Root("firewall"), app.Firewall.Name, app.Firewall.Findings, &resp.Diagnostics)
	}
	r.setModelFromApp(&plan, app, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if len(audiences) > 0 {
		declared, err := r.client.UpdateAppIdentityAudiences(ctx, app.ID, audiences)
		if err != nil {
			resp.Diagnostics.AddError("Error setting app identity audiences", err.Error())
			return
		}
		app.IdentityAudiences = declared.IdentityAudiences
		plan.IdentityAudiences, _ = types.ListValueFrom(ctx, types.StringType, declared.IdentityAudiences)
		r.setModelFromApp(&plan, app, &resp.Diagnostics)
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	if err := awaitDeployment(ctx, r.client.Client, app, plan.WaitForRollout.ValueBool()); err != nil {
		resp.Diagnostics.AddError("Error deploying app", err.Error())
		return
	}

	if firewall != "" {
		if err := r.awaitFirewall(ctx, app.ID, app.Name, answeredFirewallID(app.Firewall, firewall)); err != nil {
			resp.Diagnostics.AddError("Error attaching firewall", err.Error())
			return
		}
		app, err = r.client.GetApp(ctx, app.ID)
		if err != nil {
			resp.Diagnostics.AddError("Error reading app", err.Error())
			return
		}
	}

	r.setModelFromApp(&plan, app, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// awaitFirewall waits until the edge enforces the firewall whose id is want
// on the app, or no firewall when want is empty.
func (r *AppResource) awaitFirewall(ctx context.Context, appID, name, want string) error {
	return awaitAttachedFirewall(ctx, "app "+name, want, func(ctx context.Context) (*client.FirewallRef, error) {
		app, err := r.client.GetApp(ctx, appID)
		if err != nil {
			return nil, err
		}
		return app.Firewall, nil
	})
}

func (r *AppResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state AppResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	app, err := r.client.GetApp(ctx, state.ID.ValueString())
	if err != nil {
		if apiErr, ok := err.(*client.APIError); ok && apiErr.StatusCode == 404 {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading app", err.Error())
		return
	}

	r.setModelFromApp(&state, app, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// withReleaseOutput adds what a failed deploy's release command printed to its
// error: one log read, made only once the deploy has failed.
func withReleaseOutput(ctx context.Context, c *client.Client, dep *client.Deployment, err error) error {
	if len(dep.ReleaseCommand) == 0 {
		return err
	}
	logs, readErr := c.GetReleaseLogs(ctx, dep)
	switch {
	case readErr != nil:
		return fmt.Errorf("%w\n\nthe release command's output could not be read: %v", err, readErr)
	case strings.TrimSpace(logs) != "":
		return fmt.Errorf("%w\n\n--- release command output ---\n%s", err, strings.TrimSpace(logs))
	}
	return err
}

// awaitDeployment follows the app's newest deployment record and fails the apply
// on a failed one, carrying the API's message. Every create and deploy ends here.
// The API answers both with the app and records the outcome on the deployment: a
// release-gated call returns while the release command still runs as a Job, so a
// migration can outlive an HTTP timeout, and the record stays 'releasing' until the
// gate passes; a call whose rollout the cluster refused returns with the record
// already failed. Both are always followed. The record then says 'deploying' until
// the rollout ends, and 'waking' before it while a sleeping app's previous version
// comes up; both are followed unless waitForRollout is off. The app the
// call returned is the fallback when no record was written.
func awaitDeployment(ctx context.Context, c *client.Client, app *client.App, waitForRollout bool) error {
	failed := fmt.Errorf("the deploy failed; `fpcloud app deployments %s` has its record", app.ID)
	deadline := time.Now().Add(30 * time.Minute)
	for {
		deps, err := c.ListDeployments(ctx, app.ID)
		if err != nil {
			return err
		}
		if len(deps) == 0 {
			if app.Status == "failed" {
				return failed
			}
			return nil
		}
		switch deps[0].Status {
		case "releasing":
		case "deploying", "waking":
			if !waitForRollout {
				return nil
			}
		case "failed":
			err := failed
			if msg := deps[0].Message; msg != "" {
				err = fmt.Errorf("the deploy failed: %s", msg)
			}
			return withReleaseOutput(ctx, c, deps[0], err)
		default:
			if app.Status == "failed" {
				return failed
			}
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for the rollout to finish; `fpcloud app deployments %s` has its state", app.ID)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func (r *AppResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state AppResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	app := r.converge(ctx, &plan, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	r.setModelFromApp(&plan, app, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// converge brings the app state describes to plan, one change at a time, and
// answers the app as it then stands. Update runs it from the prior state, and
// an adoption from the existing app read as state.
func (r *AppResource) converge(ctx context.Context, plan, state *AppResourceModel, diags *diag.Diagnostics) *client.App {
	appID := state.ID.ValueString()

	// The firewall moves first: an apply that narrows who reaches the app does
	// not wait on a deploy to do it, and does not lose the change to a deploy
	// that fails.
	if attach, detach := firewallTarget(plan.Firewall, plan.FirewallID, state.Firewall, state.FirewallID); attach || detach {
		want := ""
		if detach {
			if err := r.client.DetachAppFirewall(ctx, appID); err != nil {
				diags.AddError("Error detaching firewall", err.Error())
				return nil
			}
		} else {
			ref, err := r.client.AttachAppFirewall(ctx, appID, client.AttachFirewallRequest{Firewall: plan.Firewall.ValueString()})
			if err != nil {
				diags.AddError("Error attaching firewall", err.Error())
				return nil
			}
			warnFindings(path.Root("firewall"), ref.Name, ref.Findings, diags)
			want = answeredFirewallID(ref, plan.Firewall.ValueString())
		}
		if err := r.awaitFirewall(ctx, appID, state.Name.ValueString(), want); err != nil {
			diags.AddError("Error applying firewall", err.Error())
			return nil
		}
	}

	deployingImage := plan.Image.ValueString() != state.Image.ValueString()
	releaseCommandChanged := !plan.ReleaseCommand.Equal(state.ReleaseCommand)

	// Update the container command/args/release command if any changed. A
	// non-nil pointer (including an empty slice) replaces the value; an empty
	// slice clears the override back to the image defaults (or drops the
	// release phase).
	//
	// A release command changing alongside the image is not sent here at all —
	// it rides the deploy below, which is the request that runs it (ADR-110).
	// Configured separately, the apply that introduces a release command is the
	// one deploy that does not run it, and reports success having rolled out
	// new code past the migration that was added to gate it.
	if !plan.Command.Equal(state.Command) || !plan.Args.Equal(state.Args) || (releaseCommandChanged && !deployingImage) {
		command := stringListToSlice(ctx, plan.Command, diags)
		args := stringListToSlice(ctx, plan.Args, diags)
		if diags.HasError() {
			return nil
		}
		var releaseCommand *[]string
		if releaseCommandChanged && !deployingImage {
			v := stringListToSlice(ctx, plan.ReleaseCommand, diags)
			if diags.HasError() {
				return nil
			}
			releaseCommand = &v
		}
		_, err := r.client.UpdateAppCommand(ctx, appID, &command, &args, releaseCommand)
		if err != nil {
			diags.AddError("Error updating app command", err.Error())
			return nil
		}
	}

	// Deploy new image if it changed.
	if deployingImage {
		deployReq := client.DeployRequest{Image: plan.Image.ValueString()}
		if !plan.Release.IsUnknown() && !plan.Release.IsNull() {
			deployReq.Release = plan.Release.ValueString()
		}
		if releaseCommandChanged {
			v := stringListToSlice(ctx, plan.ReleaseCommand, diags)
			if diags.HasError() {
				return nil
			}
			deployReq.ReleaseCommand = &v
		}
		deployed, err := r.client.DeployApp(ctx, appID, deployReq)
		if err != nil {
			diags.AddError("Error deploying app", err.Error())
			return nil
		}
		if err := awaitDeployment(ctx, r.client.Client, deployed, plan.WaitForRollout.ValueBool()); err != nil {
			diags.AddError("Error deploying app", err.Error())
			return nil
		}
	}

	// Update the cosmetic display name if it changed.
	if plan.DisplayName.ValueString() != state.DisplayName.ValueString() {
		_, err := r.client.UpdateAppDisplayName(ctx, appID, plan.DisplayName.ValueString())
		if err != nil {
			diags.AddError("Error updating app display name", err.Error())
			return nil
		}
	}

	// Update the vanity host override if it changed. An empty string clears it
	// back to the derived host (the API accepts a non-nil pointer to "").
	if plan.URLSlug.ValueString() != state.URLSlug.ValueString() {
		_, err := r.client.UpdateAppURLSlug(ctx, appID, plan.URLSlug.ValueString())
		if err != nil {
			diags.AddError("Error updating app URL slug", err.Error())
			return nil
		}
	}

	// Apply a changed security context. Updated in place rather than replacing the
	// app: this block is how an app opts out of the non-root requirement, and
	// destroying and recreating an app to revoke an exception would make the
	// safer setting the more disruptive one. Removing the block clears it, which
	// the API expresses as a null security_context.
	if !plan.SecurityContext.Equal(state.SecurityContext) {
		sc := securityContextFromModel(ctx, plan.SecurityContext, diags)
		if diags.HasError() {
			return nil
		}
		_, err := r.client.SetAppSecurityContext(ctx, appID, sc)
		if err != nil {
			diags.AddError("Error updating app security context", err.Error())
			return nil
		}
	}

	// Scratch directories change in place and roll the app. Removing the
	// attribute removes them all. An unknown plan value is not a request to
	// change anything.
	if !plan.VolumeMounts.IsUnknown() && !plan.VolumeMounts.Equal(state.VolumeMounts) {
		mounts := volumeMountsFromModel(ctx, plan.VolumeMounts, diags)
		if diags.HasError() {
			return nil
		}
		if _, err := r.client.SetAppVolumeMounts(ctx, appID, mounts); err != nil {
			diags.AddError("Error updating app volume mounts", err.Error())
			return nil
		}
	}

	if !plan.IdentityAudiences.IsUnknown() && !plan.IdentityAudiences.Equal(state.IdentityAudiences) {
		var audiences []string
		diags.Append(plan.IdentityAudiences.ElementsAs(ctx, &audiences, false)...)
		if diags.HasError() {
			return nil
		}
		if _, err := r.client.UpdateAppIdentityAudiences(ctx, appID, audiences); err != nil {
			diags.AddError("Error updating app identity audiences", err.Error())
			return nil
		}
	}

	// An unknown plan value is not a request to change anything — sending it would
	// serialize to no routes and silently clear the carve-outs the app already has.
	if !plan.Routes.IsUnknown() && !plan.Routes.Equal(state.Routes) {
		_, err := r.client.UpdateAppRoutes(ctx, appID, routesFromModel(ctx, plan.Routes, diags))
		if diags.HasError() {
			return nil
		}
		if err != nil {
			diags.AddError("Error updating app routes", err.Error())
			return nil
		}
	}

	// Like routes, an unknown plan value is not a request to change anything — sending it would clear the probes the app
	// already declares back to their defaults.
	if !plan.Probes.IsUnknown() && !plan.Probes.Equal(state.Probes) {
		_, err := r.client.UpdateAppProbes(ctx, appID, probesFromModel(ctx, plan.Probes, diags))
		if diags.HasError() {
			return nil
		}
		if err != nil {
			diags.AddError("Error updating app probes", err.Error())
			return nil
		}
	}

	// Update scaling if any scaling attributes changed.
	if plan.MinScale.ValueInt64() != state.MinScale.ValueInt64() ||
		plan.MaxScale.ValueInt64() != state.MaxScale.ValueInt64() ||
		plan.CPULimit.ValueString() != state.CPULimit.ValueString() ||
		plan.MemoryLimit.ValueString() != state.MemoryLimit.ValueString() {

		minScale := int32(plan.MinScale.ValueInt64())
		maxScale := int32(plan.MaxScale.ValueInt64())
		scaleReq := client.ScaleRequest{
			MinScale:    &minScale,
			MaxScale:    &maxScale,
			CPULimit:    plan.CPULimit.ValueString(),
			MemoryLimit: plan.MemoryLimit.ValueString(),
		}
		_, err := r.client.ScaleApp(ctx, appID, scaleReq)
		if err != nil {
			diags.AddError("Error scaling app", err.Error())
			return nil
		}
	}

	// Sync env: the diff between the old and new maps, literals and secret
	// references alike, sent as one change, so the app rolls once onto all of
	// it and never starts a pod with part of it. A variable that moves between
	// the two maps is one entry replaced, never unset: setting the new shape
	// drops the old one, so a key the other map now holds is not removed.
	var planEnv, stateEnv map[string]string
	if !plan.Env.IsNull() && !plan.Env.IsUnknown() {
		diags.Append(plan.Env.ElementsAs(ctx, &planEnv, false)...)
	}
	if !state.Env.IsNull() && !state.Env.IsUnknown() {
		diags.Append(state.Env.ElementsAs(ctx, &stateEnv, false)...)
	}
	planSecretEnv := secretEnvFromModel(ctx, plan.SecretEnv, diags)
	stateSecretEnv := secretEnvFromModel(ctx, state.SecretEnv, diags)
	if diags.HasError() {
		return nil
	}

	var change client.UpdateConfigRequest
	for _, k := range sortedKeys(stateEnv, stateSecretEnv) {
		_, literal := planEnv[k]
		_, ref := planSecretEnv[k]
		if !literal && !ref {
			change.Unset = append(change.Unset, k)
		}
	}
	for _, k := range sortedKeys(planEnv, nil) {
		v := planEnv[k]
		_, wasRef := stateSecretEnv[k]
		if oldVal, exists := stateEnv[k]; !exists || oldVal != v || wasRef {
			change.Set = append(change.Set, client.ConfigEntry{Key: k, Value: v})
		}
	}
	for _, k := range sortedKeys(nil, planSecretEnv) {
		ref := planSecretEnv[k]
		_, wasLiteral := stateEnv[k]
		if old, exists := stateSecretEnv[k]; !exists || old != ref || wasLiteral {
			change.Set = append(change.Set, client.ConfigEntry{Key: k, SecretRef: &client.SecretRef{Secret: ref.Secret, Path: ref.Path}})
		}
	}
	if len(change.Set) > 0 || len(change.Unset) > 0 {
		if _, err := r.client.UpdateConfig(ctx, appID, change); err != nil {
			diags.AddError("Error updating env", err.Error())
			return nil
		}
	}

	// Read the settled app and write THAT, rather than whichever call above
	// happened to run last. Every one of them answers with the app as it stood
	// mid-request, so the response that reached state depended on which
	// attributes the config changed, and a half-applied app's computed
	// attributes never matched what the API then served
	// (fogpipe/cloud-workspace#226).
	app, err := r.client.GetApp(ctx, appID)
	if err != nil {
		diags.AddError("Error reading app", err.Error())
		return nil
	}
	return app
}

// adopt takes the existing app into state and converges it to plan. What
// only a create sets is compared first, and a difference is refused naming
// each attribute: converging could not change it, and recording it would fail
// the apply on the planned value.
func (r *AppResource) adopt(ctx context.Context, plan *AppResourceModel, existing *client.App, resp *resource.CreateResponse) {
	var fixed []string
	if v := plan.Type; !v.IsUnknown() && v.ValueString() != existing.Type {
		fixed = append(fixed, fmt.Sprintf("type is %q, the configuration says %q", existing.Type, v.ValueString()))
	}
	if v := plan.Port; !v.IsUnknown() && !v.IsNull() && v.ValueInt64() != int64(existing.Port) {
		fixed = append(fixed, fmt.Sprintf("port is %d, the configuration says %d", existing.Port, v.ValueInt64()))
	}
	if v := plan.Ingress; !v.IsUnknown() && v.ValueString() != existing.Ingress {
		fixed = append(fixed, fmt.Sprintf("ingress is %q, the configuration says %q", existing.Ingress, v.ValueString()))
	}
	if len(fixed) > 0 {
		resp.Diagnostics.AddError("Error adopting existing app",
			fmt.Sprintf("App %q already exists and differs from the configuration in what only a create sets:\n  %s\nChange the configuration to match, or delete the app so it is created as configured.",
				existing.Name, strings.Join(fixed, "\n  ")))
		return
	}

	adopted := *plan
	r.setModelFromApp(&adopted, existing, &resp.Diagnostics)
	adopted.Env, adopted.SecretEnv = r.readEnv(ctx, existing.ID, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	// Recorded before it converges, so a step that fails leaves the app in
	// state as it stands and the next apply carries on from there.
	resp.Diagnostics.Append(resp.State.Set(ctx, &adopted)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// A value the plan leaves unknown is the platform's to decide, and the
	// existing app has decided it: the plan takes it rather than reading as a
	// change to it.
	knownOr(plan, &adopted)
	app := r.converge(ctx, plan, &adopted, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	r.setModelFromApp(plan, app, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// knownOr sets every attribute of plan that is unknown to the one in from.
func knownOr(plan, from *AppResourceModel) {
	p, f := reflect.ValueOf(plan).Elem(), reflect.ValueOf(from).Elem()
	for i := range p.NumField() {
		if v, ok := p.Field(i).Interface().(attr.Value); ok && v.IsUnknown() {
			p.Field(i).Set(f.Field(i))
		}
	}
}

// readEnv reads an app's env as the model holds it: literals in env, secret
// references in secret_env, each null when the app has none.
func (r *AppResource) readEnv(ctx context.Context, appID string, diags *diag.Diagnostics) (types.Map, types.Map) {
	refType := types.ObjectType{AttrTypes: map[string]attr.Type{"secret": types.StringType, "path": types.StringType}}
	env, refs := types.MapNull(types.StringType), types.MapNull(refType)
	entries, err := r.client.ListConfig(ctx, appID)
	if err != nil {
		diags.AddError("Error reading app env", err.Error())
		return env, refs
	}
	literals, references := map[string]attr.Value{}, map[string]attr.Value{}
	for _, e := range entries {
		if e.SecretRef == nil {
			literals[e.Key] = types.StringValue(e.Value)
			continue
		}
		path := types.StringNull()
		if e.SecretRef.Path != "" {
			path = types.StringValue(e.SecretRef.Path)
		}
		obj, d := types.ObjectValue(refType.AttrTypes, map[string]attr.Value{"secret": types.StringValue(e.SecretRef.Secret), "path": path})
		diags.Append(d...)
		references[e.Key] = obj
	}
	if len(literals) > 0 {
		m, d := types.MapValue(types.StringType, literals)
		diags.Append(d...)
		env = m
	}
	if len(references) > 0 {
		m, d := types.MapValue(refType, references)
		diags.Append(d...)
		refs = m
	}
	return env, refs
}

// ModifyPlan resolves a changed `project` and a changed `firewall`, each once:
// another spelling of the same project is an update that writes nothing, and
// another spelling of the attached firewall attaches nothing.
func (r *AppResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var state, config AppResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if planReferences(ctx, r.client, req, resp, projectReference) {
		// A new project is a new app, created with the firewall the
		// configuration names in that project; there is nothing to compare.
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("firewall_id"), types.StringUnknown())...)
		return
	}
	if resp.Diagnostics.HasError() {
		return
	}
	firewallID := planFirewallReference(ctx, r.client.Client, referenceTarget(state.Project, state.ProjectID), config.Firewall, state.Firewall, state.FirewallID, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("firewall_id"), firewallID)...)
}

func (r *AppResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state AppResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteApp(ctx, state.ID.ValueString())
	if err != nil {
		if apiErr, ok := err.(*client.APIError); ok && apiErr.StatusCode == 404 {
			return
		}
		resp.Diagnostics.AddError("Error deleting app", err.Error())
	}
}

// ImportState accepts an app id (UUID) or a "project/name" pair where project
// is a project id or name. The id is tried first; on a miss the value is
// resolved as project/name via the list API.
func (r *AppResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id := req.ID
	if _, err := r.client.GetApp(ctx, id); err == nil {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
		return
	} else if !isNotFound(err) {
		resp.Diagnostics.AddError("Error importing app", err.Error())
		return
	}

	parts := strings.SplitN(id, "/", 2)
	if len(parts) != 2 {
		resp.Diagnostics.AddError(
			"Error importing app",
			fmt.Sprintf("%q is not a known app id; import by name requires a \"project/name\" identifier", id),
		)
		return
	}
	app, err := r.findAppByName(ctx, parts[0], parts[1])
	if err != nil {
		resp.Diagnostics.AddError(
			"Error importing app",
			fmt.Sprintf("could not resolve app %q: %s", id, err.Error()),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), app.ID)...)
}

// findAppByName resolves an app by name within a project. projectRef is a
// project reference as providerData.projectID takes it.
func (r *AppResource) findAppByName(ctx context.Context, projectRef, name string) (*client.App, error) {
	projectID, err := r.client.projectID(ctx, projectRef)
	if isNotFound(err) {
		return nil, fmt.Errorf("project %q is %w", projectRef, errNotAccessible)
	}
	if err != nil {
		return nil, err
	}

	apps, err := r.client.ListApps(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, a := range apps {
		if a.Name == name {
			return a, nil
		}
	}
	return nil, fmt.Errorf("app %q in project %q is %w", name, projectRef, errNotAccessible)
}

// routeAttrTypes returns the attribute types for the route object.
func routeAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"path":       types.StringType,
		"visibility": types.StringType,
	}
}

// probeSchema builds one liveness/readiness/startup block. success_threshold is
// offered on all three because the schema is shared, but the API rejects a value
// above 1 on liveness and startup — Kubernetes requires it there.
func probeSchema(description, fallback string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: description + " " + fallback,
		Optional:    true,
		Attributes: map[string]schema.Attribute{
			"path": schema.StringAttribute{
				Description: "HTTP path this probe requests, e.g. '/healthz'. Without one, readiness connects to the port and liveness and startup are off.",
				Optional:    true,
			},
			"initial_delay_seconds": schema.Int64Attribute{
				Description: "Seconds to wait after the container starts before the first check. Defaults to 0.",
				Optional:    true,
			},
			"period_seconds": schema.Int64Attribute{
				Description: "Seconds between checks. Defaults to 10, or 60 on liveness.",
				Optional:    true,
			},
			"timeout_seconds": schema.Int64Attribute{
				Description: "Seconds before a check counts as failed. Defaults to 5.",
				Optional:    true,
			},
			"failure_threshold": schema.Int64Attribute{
				Description: "Consecutive failures before the probe acts. Defaults to 3, or 5 on liveness.",
				Optional:    true,
			},
			"success_threshold": schema.Int64Attribute{
				Description: "Consecutive successes before the probe counts as passing. Readiness only — " +
					"Kubernetes requires 1 for liveness and startup, and the API rejects anything else there.",
				Optional: true,
			},
		},
	}
}

func probeSpecAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"path":                  types.StringType,
		"initial_delay_seconds": types.Int64Type,
		"period_seconds":        types.Int64Type,
		"timeout_seconds":       types.Int64Type,
		"failure_threshold":     types.Int64Type,
		"success_threshold":     types.Int64Type,
	}
}

func probesAttrTypes() map[string]attr.Type {
	spec := types.ObjectType{AttrTypes: probeSpecAttrTypes()}
	return map[string]attr.Type{"liveness": spec, "readiness": spec, "startup": spec}
}

// probeSpecToObject converts one probe from the API into state. The API omits a
// field it does not have, which decodes to the Go zero value — mapped back to
// null here, not to 0. Writing 0 where the config said nothing would report an
// inconsistent result after apply, and 0 is not what the field means: unset is
// "inherit the probe's default".
func probeSpecToObject(spec *client.ProbeSpec, diags *diag.Diagnostics) attr.Value {
	if spec == nil {
		return types.ObjectNull(probeSpecAttrTypes())
	}
	orNull := func(v int) attr.Value {
		if v == 0 {
			return types.Int64Null()
		}
		return types.Int64Value(int64(v))
	}
	path := types.StringNull()
	if spec.Path != "" {
		path = types.StringValue(spec.Path)
	}
	obj, d := types.ObjectValue(probeSpecAttrTypes(), map[string]attr.Value{
		"path":                  path,
		"initial_delay_seconds": orNull(spec.InitialDelaySeconds),
		"period_seconds":        orNull(spec.PeriodSeconds),
		"timeout_seconds":       orNull(spec.TimeoutSeconds),
		"failure_threshold":     orNull(spec.FailureThreshold),
		"success_threshold":     orNull(spec.SuccessThreshold),
	})
	diags.Append(d...)
	return obj
}

// setProbesOnModel converts the API's per-probe overrides to the Terraform model.
func setProbesOnModel(model *AppResourceModel, probes *client.ProbeOverrides, diags *diag.Diagnostics) {
	if probes == nil || (probes.Liveness == nil && probes.Readiness == nil && probes.Startup == nil) {
		model.Probes = types.ObjectNull(probesAttrTypes())
		return
	}
	obj, d := types.ObjectValue(probesAttrTypes(), map[string]attr.Value{
		"liveness":  probeSpecToObject(probes.Liveness, diags),
		"readiness": probeSpecToObject(probes.Readiness, diags),
		"startup":   probeSpecToObject(probes.Startup, diags),
	})
	diags.Append(d...)
	model.Probes = obj
}

// probeSpecFromObject converts one configured probe block into a client spec. A
// null block yields nil, which is what leaves that probe on the shared health
// check.
func probeSpecFromObject(ctx context.Context, o types.Object, diags *diag.Diagnostics) *client.ProbeSpec {
	if o.IsNull() || o.IsUnknown() {
		return nil
	}
	var m ProbeSpecModel
	diags.Append(o.As(ctx, &m, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}
	return &client.ProbeSpec{
		Path:                m.Path.ValueString(),
		InitialDelaySeconds: int(m.InitialDelaySeconds.ValueInt64()),
		PeriodSeconds:       int(m.PeriodSeconds.ValueInt64()),
		TimeoutSeconds:      int(m.TimeoutSeconds.ValueInt64()),
		FailureThreshold:    int(m.FailureThreshold.ValueInt64()),
		SuccessThreshold:    int(m.SuccessThreshold.ValueInt64()),
	}
}

// probesFromModel converts the configured probes block into client overrides. A
// null or unknown block yields nil, which the update endpoint reads as "put all
// three back on the shared health check".
func probesFromModel(ctx context.Context, o types.Object, diags *diag.Diagnostics) *client.ProbeOverrides {
	if o.IsNull() || o.IsUnknown() {
		return nil
	}
	var m ProbeOverridesModel
	diags.Append(o.As(ctx, &m, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}
	probes := &client.ProbeOverrides{
		Liveness:  probeSpecFromObject(ctx, m.Liveness, diags),
		Readiness: probeSpecFromObject(ctx, m.Readiness, diags),
		Startup:   probeSpecFromObject(ctx, m.Startup, diags),
	}
	if probes.Liveness == nil && probes.Readiness == nil && probes.Startup == nil {
		return nil
	}
	return probes
}

// setRoutesOnModel converts the API's route carve-outs to the Terraform model.
func setRoutesOnModel(model *AppResourceModel, routes []client.Route, diags *diag.Diagnostics) {
	if len(routes) == 0 {
		model.Routes = types.ListNull(types.ObjectType{AttrTypes: routeAttrTypes()})
		return
	}
	elems := make([]attr.Value, len(routes))
	for i, rt := range routes {
		obj, d := types.ObjectValue(routeAttrTypes(), map[string]attr.Value{
			"path":       types.StringValue(rt.Path),
			"visibility": types.StringValue(rt.Visibility),
		})
		diags.Append(d...)
		elems[i] = obj
	}
	list, d := types.ListValue(types.ObjectType{AttrTypes: routeAttrTypes()}, elems)
	diags.Append(d...)
	model.Routes = list
}

// routesFromModel converts the configured route list into client routes. An unset
// list yields nil (no carve-outs); an empty one yields an empty slice, which the
// update endpoint reads as "clear them all".
func routesFromModel(ctx context.Context, l types.List, diags *diag.Diagnostics) []client.Route {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	var models []RouteModel
	diags.Append(l.ElementsAs(ctx, &models, false)...)
	routes := make([]client.Route, 0, len(models))
	for _, m := range models {
		// Visibility is Optional+Computed, so an omitted one arrives unknown on
		// create; internal is the server's default and the only reason to name a
		// route at all.
		visibility := "internal"
		if !m.Visibility.IsNull() && !m.Visibility.IsUnknown() && m.Visibility.ValueString() != "" {
			visibility = m.Visibility.ValueString()
		}
		routes = append(routes, client.Route{Path: m.Path.ValueString(), Visibility: visibility})
	}
	return routes
}

// setModelFromApp maps an API App response to the Terraform resource model.
// It preserves the plan's env/secret maps since they are not returned by the API.
func (r *AppResource) setModelFromApp(model *AppResourceModel, app *client.App, diags *diag.Diagnostics) {
	// Not the API's to answer, so an imported app has nothing to read it from.
	if model.WaitForRollout.IsNull() {
		model.WaitForRollout = types.BoolValue(true)
	}
	setRoutesOnModel(model, app.Routes, diags)
	setProbesOnModel(model, app.Probes, diags)
	// Everything the API echoes is read back, so a change made outside this
	// plan shows as drift (fogpipe/cloud-workspace#12). Each read preserves the
	// model's null where the API's "none" is indistinguishable from it, so a
	// round-trip of what was written is not a permanent diff.
	model.Command = stringListFromAPI(model.Command, app.Command)
	model.Args = stringListFromAPI(model.Args, app.Args)
	model.ReleaseCommand = stringListFromAPI(model.ReleaseCommand, app.ReleaseCommand)
	setVolumeMountsOnModel(model, app.VolumeMounts, diags)
	setSecurityContextOnModel(model, app.SecurityContext, diags)
	model.ID = types.StringValue(app.ID)
	setProjectReference(&model.Project, &model.ProjectID, app.ProjectID)
	model.Name = types.StringValue(app.Name)
	model.DisplayName = types.StringValue(app.DisplayName)
	model.URLSlug = types.StringValue(app.URLSlug)
	model.Image = types.StringValue(app.Image)
	model.Release = types.StringValue(app.Release)
	model.Port = types.Int64Value(int64(app.Port))
	model.Ingress = types.StringValue(app.Ingress)
	model.Type = types.StringValue(app.Type)
	model.MinScale = types.Int64Value(int64(app.MinScale))
	model.MaxScale = types.Int64Value(int64(app.MaxScale))
	model.CPULimit = types.StringValue(app.CPULimit)
	model.MemoryLimit = types.StringValue(app.MemoryLimit)
	model.Firewall, model.FirewallID = attachedFirewall(app.Firewall, model.Firewall, model.FirewallID)
	model.Status = types.StringValue(app.Status)
	model.URL = types.StringValue(app.URL)
	model.CreatedAt = types.StringValue(app.CreatedAt.String())
	model.UpdatedAt = types.StringValue(app.UpdatedAt.String())
	// Note: env and secret maps are preserved from the plan/state — not returned by API.
	model.ServiceAccount = types.StringValue(app.ServiceAccount)
	model.IdentityTokenFile = types.StringValue(app.IdentityTokenFile)
	model.IdentitySubject = types.StringValue(app.IdentitySubject)
	model.IdentityAudiences = stringListFromAPI(model.IdentityAudiences, app.IdentityAudiences)
}

// stringListFromAPI reads a string list the API echoed. The API's "none" is an
// empty list, which a config expresses by leaving the attribute out — so an
// empty answer keeps the model's null (or its explicit empty list) rather than
// becoming a diff between null and [].
func stringListFromAPI(prior types.List, vals []string) types.List {
	if len(vals) == 0 {
		// An explicit `[]` in the config and the API's "nothing" are the same
		// value, and only that one survives. A prior with elements does not:
		// keeping it read an app whose release command had been cleared
		// outside Terraform as still carrying the configured one, so the
		// drift was invisible to plan and every deploy from then on skipped
		// the migration (fogpipe/cloud-workspace#348).
		if !prior.IsNull() && !prior.IsUnknown() && len(prior.Elements()) == 0 {
			return prior
		}
		return types.ListNull(types.StringType)
	}
	elems := make([]attr.Value, len(vals))
	for i, v := range vals {
		elems[i] = types.StringValue(v)
	}
	return types.ListValueMust(types.StringType, elems)
}

func volumeMountAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"mount_path": types.StringType,
		"empty_dir":  types.ObjectType{AttrTypes: map[string]attr.Type{}},
	}
}

// setVolumeMountsOnModel reads the mounts the API echoed into the model. None
// reads as null, matching a config with no volume_mounts.
func setVolumeMountsOnModel(model *AppResourceModel, mounts []client.VolumeMount, diags *diag.Diagnostics) {
	if len(mounts) == 0 {
		model.VolumeMounts = types.ListNull(types.ObjectType{AttrTypes: volumeMountAttrTypes()})
		return
	}
	elems := make([]attr.Value, len(mounts))
	for i, m := range mounts {
		emptyDir := types.ObjectNull(map[string]attr.Type{})
		if m.EmptyDir != nil {
			emptyDir = types.ObjectValueMust(map[string]attr.Type{}, map[string]attr.Value{})
		}
		obj, d := types.ObjectValue(volumeMountAttrTypes(), map[string]attr.Value{
			"mount_path": types.StringValue(m.MountPath),
			"empty_dir":  emptyDir,
		})
		diags.Append(d...)
		elems[i] = obj
	}
	list, d := types.ListValue(types.ObjectType{AttrTypes: volumeMountAttrTypes()}, elems)
	diags.Append(d...)
	model.VolumeMounts = list
}

func securityContextAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"run_as_user":               types.Int64Type,
		"run_as_group":              types.Int64Type,
		"fs_group":                  types.Int64Type,
		"run_as_non_root":           types.BoolType,
		"read_only_root_filesystem": types.BoolType,
	}
}

// setSecurityContextOnModel reads the security context the API echoed. The two
// booleans are omitted on the wire when false and default to false in the
// schema, so absent and false are the same value on both sides.
func setSecurityContextOnModel(model *AppResourceModel, sc *client.SecurityContext, diags *diag.Diagnostics) {
	if sc == nil {
		model.SecurityContext = types.ObjectNull(securityContextAttrTypes())
		return
	}
	optionalInt := func(v *int64) types.Int64 {
		if v == nil {
			return types.Int64Null()
		}
		return types.Int64Value(*v)
	}
	obj, d := types.ObjectValue(securityContextAttrTypes(), map[string]attr.Value{
		"run_as_user":               optionalInt(sc.RunAsUser),
		"run_as_group":              optionalInt(sc.RunAsGroup),
		"fs_group":                  optionalInt(sc.FSGroup),
		"run_as_non_root":           types.BoolValue(sc.RunAsNonRoot),
		"read_only_root_filesystem": types.BoolValue(sc.ReadOnlyRootFilesystem),
	})
	diags.Append(d...)
	model.SecurityContext = obj
}

// volumeMountsFromModel converts the Terraform volume_mounts list to client
// VolumeMount values. A null or unknown list yields nil (the field is omitted).
func volumeMountsFromModel(ctx context.Context, l types.List, diags *diag.Diagnostics) []client.VolumeMount {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	var models []VolumeMountModel
	diags.Append(l.ElementsAs(ctx, &models, false)...)
	if diags.HasError() {
		return nil
	}
	out := make([]client.VolumeMount, len(models))
	for i, m := range models {
		out[i] = client.VolumeMount{MountPath: m.MountPath.ValueString()}
		if !m.EmptyDir.IsNull() {
			out[i].EmptyDir = &client.EmptyDir{}
		}
	}
	return out
}

// securityContextFromModel converts the Terraform security_context object to a
// client SecurityContext. A null or unknown object yields nil (image default).
func securityContextFromModel(ctx context.Context, o types.Object, diags *diag.Diagnostics) *client.SecurityContext {
	if o.IsNull() || o.IsUnknown() {
		return nil
	}
	var m SecurityContextModel
	diags.Append(o.As(ctx, &m, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}
	sc := &client.SecurityContext{
		RunAsNonRoot:           m.RunAsNonRoot.ValueBool(),
		ReadOnlyRootFilesystem: m.ReadOnlyRootFilesystem.ValueBool(),
	}
	if !m.RunAsUser.IsNull() && !m.RunAsUser.IsUnknown() {
		v := m.RunAsUser.ValueInt64()
		sc.RunAsUser = &v
	}
	if !m.RunAsGroup.IsNull() && !m.RunAsGroup.IsUnknown() {
		v := m.RunAsGroup.ValueInt64()
		sc.RunAsGroup = &v
	}
	if !m.FSGroup.IsNull() && !m.FSGroup.IsUnknown() {
		v := m.FSGroup.ValueInt64()
		sc.FSGroup = &v
	}
	return sc
}

// stringListToSlice converts a Terraform string list to a Go slice. A null or
// unknown list yields nil (the request field is then omitted).
func stringListToSlice(ctx context.Context, l types.List, diags *diag.Diagnostics) []string {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	var out []string
	diags.Append(l.ElementsAs(ctx, &out, false)...)
	return out
}

// secretEnvModel is one secret_env entry as the configuration writes it.
type secretEnvModel struct {
	Secret types.String `tfsdk:"secret"`
	Path   types.String `tfsdk:"path"`
}

// sortedKeys is every key of either map, once each and in order, so a change
// is sent the same way on every apply.
func sortedKeys(literals map[string]string, refs map[string]client.SecretRef) []string {
	seen := map[string]bool{}
	var keys []string
	for k := range literals {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for k := range refs {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// secretEnvFromModel reads a secret_env map into the client's shape; a null or
// unknown map is no entries.
func secretEnvFromModel(ctx context.Context, m types.Map, diags *diag.Diagnostics) map[string]client.SecretRef {
	if m.IsNull() || m.IsUnknown() {
		return nil
	}
	var entries map[string]secretEnvModel
	diags.Append(m.ElementsAs(ctx, &entries, false)...)
	if diags.HasError() {
		return nil
	}
	out := make(map[string]client.SecretRef, len(entries))
	for k, e := range entries {
		out[k] = client.SecretRef{Secret: e.Secret.ValueString(), Path: e.Path.ValueString()}
	}
	return out
}

var _ resource.ResourceWithUpgradeState = &AppResource{}

// UpgradeState moves a state written against an earlier schema version to the
// current one. The framework does not chain upgraders: each one is handed the
// state as its version wrote it and returns the current version's, so each
// upgrader applies every step since its version.
//
// Version 2 held the project in `project_id`, as the id the API answered; it
// is now `project`, as written, beside the computed `project_id`. Version 3
// held the shared health check, which an app no longer has.
func (r *AppResource) UpgradeState(context.Context) map[int64]resource.StateUpgrader {
	v2 := moveReference("project_id", projectReference)
	return map[int64]resource.StateUpgrader{
		0: rawStateUpgrader(r, "app", upgradeAppStateV0, upgradeAppStateV1, v2),
		1: rawStateUpgrader(r, "app", upgradeAppStateV1, v2),
		2: rawStateUpgrader(r, "app", v2),
		3: rawStateUpgrader(r, "app"),
	}
}

// upgradeAppStateV1 rewrites version 1's mounts, {source, name, mount_path,
// sub_path}, as scratch directories. An emptydir becomes {mount_path,
// empty_dir: {}}; a ConfigMap or Secret mount is dropped, as the API dropped
// it, since only an app's own config and database CA could be mounted and the
// platform delivers both itself. No mount left reads as null, as the API's
// readback of an app without mounts does.
func upgradeAppStateV1(raw map[string]json.RawMessage) error {
	prior, ok := raw["volume_mounts"]
	if !ok || string(prior) == "null" {
		return nil
	}
	var mounts []struct {
		Source    string `json:"source"`
		MountPath string `json:"mount_path"`
	}
	if err := json.Unmarshal(prior, &mounts); err != nil {
		return fmt.Errorf("volume_mounts: %w", err)
	}
	type scratch struct {
		MountPath string   `json:"mount_path"`
		EmptyDir  struct{} `json:"empty_dir"`
	}
	var kept []scratch
	for _, m := range mounts {
		if m.Source == "emptydir" {
			kept = append(kept, scratch{MountPath: m.MountPath})
		}
	}
	if len(kept) == 0 {
		raw["volume_mounts"] = json.RawMessage("null")
		return nil
	}
	out, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	raw["volume_mounts"] = out
	return nil
}

// upgradeAppStateV0 translates `replicas`, the one attribute removed before the
// schema was versioned that carries meaning.
func upgradeAppStateV0(raw map[string]json.RawMessage) error {
	// `replicas` was a fixed size beside bounds nothing read; both bounds now
	// equal the count it ran, so a config rewritten from `replicas = n` to
	// `min_scale = max_scale = n` plans no change.
	var replicas float64
	if r, ok := raw["replicas"]; ok {
		_ = json.Unmarshal(r, &replicas)
	}
	if replicas < 1 {
		replicas = 1
	}
	count, _ := json.Marshal(replicas)
	raw["min_scale"] = count
	raw["max_scale"] = count
	delete(raw, "replicas")
	return nil
}

// releaseFollowsImage keeps a derived release name stable across plans and
// lets it change with the image: a release the practitioner did not set is
// unknown in a plan that changes the image, since the platform derives a new
// one, and otherwise the one in state.
type releaseFollowsImage struct{}

func (releaseFollowsImage) Description(context.Context) string {
	return "unknown when the image changes, else the value in state"
}

func (m releaseFollowsImage) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (releaseFollowsImage) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !req.ConfigValue.IsNull() {
		return // the practitioner's own name
	}
	if req.State.Raw.IsNull() {
		return // create: unknown until the platform derives it
	}
	var planImage, stateImage types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("image"), &planImage)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("image"), &stateImage)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if planImage.Equal(stateImage) {
		resp.PlanValue = req.StateValue
	}
}
