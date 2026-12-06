package provider

import (
	"context"
	"fmt"

	"github.com/fogpipe/cloud-cli/pkg/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &BucketResource{}
	_ resource.ResourceWithImportState = &BucketResource{}
	_ resource.ResourceWithModifyPlan  = &BucketResource{}
)

// BucketResource defines the resource implementation.
type BucketResource struct {
	client *providerData
}

// BucketResourceModel describes the resource data model.
type BucketResourceModel struct {
	ID        types.String `tfsdk:"id"`
	Project   types.String `tfsdk:"project"`
	ProjectID types.String `tfsdk:"project_id"`
	Name      types.String `tfsdk:"name"`
	Endpoint  types.String `tfsdk:"endpoint"`
	Region    types.String `tfsdk:"region"`
	Status    types.String `tfsdk:"status"`
	Secrets   types.Map    `tfsdk:"secrets"`

	PublicRead           types.Bool   `tfsdk:"public_read"`
	WebsiteEnabled       types.Bool   `tfsdk:"website_enabled"`
	WebsiteIndexDocument types.String `tfsdk:"website_index_document"`
	WebsiteErrorDocument types.String `tfsdk:"website_error_document"`
	URLSlug              types.String `tfsdk:"url_slug"`
	URL                  types.String `tfsdk:"url"`
	TLSStatus            types.String `tfsdk:"tls_status"`
	TLSReason            types.String `tfsdk:"tls_reason"`
	TLSNextAttempt       types.String `tfsdk:"tls_next_attempt"`
	GlobalAlias          types.String `tfsdk:"global_alias"`
	Firewall             types.String `tfsdk:"firewall"`
	FirewallID           types.String `tfsdk:"firewall_id"`
}

// NewBucketResource returns a new bucket resource.
func NewBucketResource() resource.Resource {
	return &BucketResource{}
}

func (r *BucketResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_bucket"
}

func (r *BucketResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Fogpipe S3-compatible object-storage bucket (backed by Garage). The " +
			"credentials for the bucket's initial access key are returned once, on creation.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Bucket ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project": schema.StringAttribute{
				Description: "The project, by name or id, this bucket belongs to. It records the reference " +
					"as written: another spelling of the same project changes nothing, and only a different " +
					"project forces a new bucket.",
				Required: true,
			},
			"project_id": schema.StringAttribute{
				Description: "The project's id. This is what a plan compares: the bucket is replaced when it " +
					"changes, never when `project` is merely spelled differently.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Bucket name. Changing it forces a new bucket.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"endpoint": schema.StringAttribute{
				Description: "S3 endpoint URL for the bucket.",
				Computed:    true,
			},
			"region": schema.StringAttribute{
				Description: "S3 region for the bucket.",
				Computed:    true,
			},
			"status": schema.StringAttribute{
				Description: "Current status of the bucket.",
				Computed:    true,
			},
			"secrets": schema.MapAttribute{
				ElementType: types.StringType,
				Description: "Names of the project secrets holding this bucket's read+write key, by part, the only place the key is reached from: " +
					"`access_key_id` is `<name>-access-key-id`, `secret_access_key` is `<name>-secret-access-key`. " +
					"Created and deleted with the bucket. Reference them from the app's env (fpcloud_app's " +
					"`secret_env`, `AWS_ACCESS_KEY_ID = { secret = fpcloud_bucket.x.secrets[\"access_key_id\"] }` and " +
					"`AWS_SECRET_ACCESS_KEY = { secret = fpcloud_bucket.x.secrets[\"secret_access_key\"] }`) to hand " +
					"the app the bucket; `endpoint` and `region` are plain config.",
				Computed: true,
			},
			"public_read": schema.BoolAttribute{
				Description: "Serve the bucket's objects to anyone with the URL, without a signature. " +
					"This is the property a website needs and can be had without one: an asset origin " +
					"is public_read and nothing else, with no index document and no versioned publishing. " +
					"Setting website_enabled sets this; clearing this clears website_enabled, because a " +
					"site nobody can read is not a site. Mutable in place.",
				Optional: true,
				Computed: true,
			},
			"website_enabled": schema.BoolAttribute{
				Description: "Add the static-website serving conventions to a public bucket: an index " +
					"document for a directory request, an error document for a miss, and eligibility for " +
					"SPA fallback and versioned publishing. Implies public_read. Mutable in place.",
				Optional: true,
				Computed: true,
			},
			"website_index_document": schema.StringAttribute{
				Description: "Document served for a directory request (defaults to index.html when the website is enabled).",
				Optional:    true,
				Computed:    true,
			},
			"website_error_document": schema.StringAttribute{
				Description: "Document served on a miss (e.g. 404.html; set it to the index document for SPA fallback).",
				Optional:    true,
				Computed:    true,
			},
			"url_slug": schema.StringAttribute{
				Description: "Vanity website host label: the site moves to <url_slug>.web.<platform domain>. " +
					"Globally unique; empty reverts to the derived host. Mutable in place.",
				Optional: true,
				Computed: true,
			},
			"url": schema.StringAttribute{
				Description: "Where the bucket answers, present whenever public_read is set: the platform host while it is served, or the oldest active custom domain once one exists — an active domain replaces the platform host (ADR-130).",
				Computed:    true,
			},
			"tls_status": schema.StringAttribute{
				Description: "The website's platform-host certificate, issued or pending; empty for a bucket with no website.",
				Computed:    true,
			},
			"tls_reason": schema.StringAttribute{
				Description: "What is in the certificate's way while an issuance or a renewal fails: dns (the name does not point here; the domain's verification says what to point it at), unreachable (something in front of the platform answers the check), rate_limited (the certificate authority, for now) or platform (ours, and alerted). Empty when nothing is.",
				Computed:    true,
			},
			"tls_next_attempt": schema.StringAttribute{
				Description: "When the next issuance attempt is, RFC 3339, while one is pending after a failure.",
				Computed:    true,
			},
			"firewall": schema.StringAttribute{
				Description: "The fpcloud_firewall attached to the bucket's website, by name or id, from the " +
					"same project. It records the reference as written: another spelling of the attached " +
					"firewall attaches nothing. It applies to every host the edge serves the website on, " +
					"custom domains included, and not to the S3 endpoint. Needs website_enabled. Setting, changing or " +
					"removing it waits until the edge enforces the result. A bucket created with it set is " +
					"created with the firewall attached, so its website is never served without it. Leave it " +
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
			"global_alias": schema.StringAttribute{
				Description: "The bucket's name in the object store's global namespace — the value S3 " +
					"itself uses, and the website host label. Derived as <name>-<project>-<org>, but " +
					"read it from here rather than composing it: buckets created before that scheme " +
					"kept an older alias. This is what an `aws s3` command or a `backend \"s3\"` block needs.",
				Computed: true,
			},
		},
	}
}

func (r *BucketResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *BucketResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan BucketResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	inProject := r.client.createProjectID(ctx, plan.Project, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// The firewall rides on the create, before anything of the bucket is
	// served: attached after the website is enabled, the site is open until
	// the edge has taken the attach.
	firewall := plan.Firewall.ValueString()
	bucket, err := r.client.CreateBucket(ctx, inProject, client.CreateBucketRequest{
		Name:       plan.Name.ValueString(),
		PublicRead: optionalBool(plan.PublicRead),
		Firewall:   firewall,
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating bucket", err.Error())
		return
	}
	// What the attach warned about is on the create's answer alone, and so
	// is the id of the firewall it attached: the website writes below may
	// answer without it.
	if bucket.Firewall != nil {
		warnFindings(path.Root("firewall"), bucket.Firewall.Name, bucket.Firewall.Findings, &resp.Diagnostics)
	}
	firewallID := answeredFirewallID(bucket.Firewall, firewall)

	// Website serving + vanity slug are separate API calls layered on the bucket.
	if plan.WebsiteEnabled.ValueBool() {
		bucket, err = r.client.SetBucketWebsite(ctx, bucket.ID, client.SetBucketWebsiteRequest{
			Enabled:       true,
			IndexDocument: plan.WebsiteIndexDocument.ValueString(),
			ErrorDocument: plan.WebsiteErrorDocument.ValueString(),
		})
		if err != nil {
			resp.Diagnostics.AddError("Error enabling bucket website", err.Error())
			return
		}
	}
	if slug := plan.URLSlug.ValueString(); slug != "" {
		bucket, err = r.client.SetBucketURLSlug(ctx, bucket.ID, slug)
		if err != nil {
			resp.Diagnostics.AddError("Error setting bucket url slug", err.Error())
			return
		}
	}

	if firewall != "" {
		// The bucket exists whatever the edge reports: record it first, so a
		// firewall the edge could not take leaves a bucket Terraform knows it
		// made.
		r.apply(&plan, bucket)
		plan.Firewall, plan.FirewallID = types.StringValue(firewall), types.StringValue(firewallID)
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if bucket, err = r.awaitFirewall(ctx, bucket.ID, bucket.Name, firewallID); err != nil {
			resp.Diagnostics.AddError("Error attaching firewall", err.Error())
			return
		}
	}

	r.apply(&plan, bucket)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// setFirewall attaches the firewall written names, by name or id, to the
// bucket's website, or takes the website's firewall off when written is empty,
// waits until the edge enforces the result and returns the bucket as it then
// reads. What the attach warns about is added to diags.
func (r *BucketResource) setFirewall(ctx context.Context, bucketID, name, written string, diags *diag.Diagnostics) (*client.Bucket, error) {
	want := ""
	if written == "" {
		if err := r.client.DetachWebsiteFirewall(ctx, bucketID); err != nil {
			return nil, err
		}
	} else {
		ref, err := r.client.AttachWebsiteFirewall(ctx, bucketID, client.AttachFirewallRequest{Firewall: written})
		if err != nil {
			return nil, err
		}
		warnFindings(path.Root("firewall"), ref.Name, ref.Findings, diags)
		want = answeredFirewallID(ref, written)
	}
	return r.awaitFirewall(ctx, bucketID, name, want)
}

// awaitFirewall waits until the edge enforces the firewall whose id is want on
// the bucket's website, or no firewall when want is empty, and returns the
// bucket as it then reads.
func (r *BucketResource) awaitFirewall(ctx context.Context, bucketID, name, want string) (*client.Bucket, error) {
	var bucket *client.Bucket
	err := awaitAttachedFirewall(ctx, "the website of bucket "+name, want, func(ctx context.Context) (*client.FirewallRef, error) {
		b, err := r.client.GetBucket(ctx, bucketID)
		if err != nil {
			return nil, err
		}
		bucket = b
		return b.Firewall, nil
	})
	return bucket, err
}

func (r *BucketResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state BucketResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bucket, err := r.client.GetBucket(ctx, state.ID.ValueString())
	if err != nil {
		if apiErr, ok := err.(*client.APIError); ok && apiErr.StatusCode == 404 {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading bucket", err.Error())
		return
	}

	r.apply(&state, bucket)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *BucketResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state BucketResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Website serving and the vanity slug are mutable in place (a different
	// project and the name force replacement).
	bucket, err := r.client.GetBucket(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading bucket", err.Error())
		return
	}

	// A firewall that is being removed goes first, while the website it is on
	// is still there to take it off; one being attached goes last, once the
	// website it needs is.
	attachFirewall, detachFirewall := firewallTarget(plan.Firewall, plan.FirewallID, state.Firewall, state.FirewallID)
	if detachFirewall {
		if bucket, err = r.setFirewall(ctx, state.ID.ValueString(), state.Name.ValueString(), "", &resp.Diagnostics); err != nil {
			resp.Diagnostics.AddError("Error detaching firewall", err.Error())
			return
		}
	}

	// Public reads before the conventions: turning the website on sets it
	// anyway, and turning reads off would undo a website the same plan asked
	// for (ADR-161). An unset optional+computed attribute is unknown in the
	// plan — treat it as "keep the current value", not as a change to false.
	public := plan.PublicRead.ValueBool()
	if plan.PublicRead.IsUnknown() {
		public = state.PublicRead.ValueBool()
	}
	if public != state.PublicRead.ValueBool() {
		if bucket, err = r.client.SetBucketPublicRead(ctx, state.ID.ValueString(), public); err != nil {
			resp.Diagnostics.AddError("Error updating bucket public read", err.Error())
			return
		}
	}

	// An unset optional+computed attribute is unknown in the plan — treat it as
	// "keep the current value" rather than a change to the zero value.
	enabled := plan.WebsiteEnabled.ValueBool()
	if plan.WebsiteEnabled.IsUnknown() {
		enabled = state.WebsiteEnabled.ValueBool()
	}
	index := plan.WebsiteIndexDocument.ValueString()
	if plan.WebsiteIndexDocument.IsUnknown() {
		index = state.WebsiteIndexDocument.ValueString()
	}
	errorDoc := plan.WebsiteErrorDocument.ValueString()
	if plan.WebsiteErrorDocument.IsUnknown() {
		errorDoc = state.WebsiteErrorDocument.ValueString()
	}
	if enabled != state.WebsiteEnabled.ValueBool() ||
		index != state.WebsiteIndexDocument.ValueString() ||
		errorDoc != state.WebsiteErrorDocument.ValueString() {
		bucket, err = r.client.SetBucketWebsite(ctx, state.ID.ValueString(), client.SetBucketWebsiteRequest{
			Enabled: enabled, IndexDocument: index, ErrorDocument: errorDoc,
		})
		if err != nil {
			resp.Diagnostics.AddError("Error updating bucket website", err.Error())
			return
		}
	}

	slug := plan.URLSlug.ValueString()
	if plan.URLSlug.IsUnknown() {
		slug = state.URLSlug.ValueString()
	}
	if slug != state.URLSlug.ValueString() {
		bucket, err = r.client.SetBucketURLSlug(ctx, state.ID.ValueString(), slug)
		if err != nil {
			resp.Diagnostics.AddError("Error updating bucket url slug", err.Error())
			return
		}
	}

	if attachFirewall {
		if bucket, err = r.setFirewall(ctx, state.ID.ValueString(), state.Name.ValueString(), plan.Firewall.ValueString(), &resp.Diagnostics); err != nil {
			resp.Diagnostics.AddError("Error attaching firewall", err.Error())
			return
		}
	}

	// Read the settled bucket and write that, not whichever call above ran
	// last: only a single read is sure to carry the firewall.
	if bucket, err = r.client.GetBucket(ctx, state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error reading bucket", err.Error())
		return
	}

	r.apply(&plan, bucket)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// ModifyPlan resolves a changed `project` and a changed `firewall`, each once:
// another spelling of the same project is an update that writes nothing, and
// another spelling of the attached firewall attaches nothing.
func (r *BucketResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var state, config BucketResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, replace := planProjectReference(ctx, r.client, config.Project, state.Project, state.ProjectID, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("project_id"), projectID)...)
	if replace {
		// A new bucket in another project, created with the firewall the
		// configuration names there; there is nothing to compare.
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("project"))
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("firewall_id"), types.StringUnknown())...)
		return
	}
	firewallID := planFirewallReference(ctx, r.client.Client, projectID.ValueString(), config.Firewall, state.Firewall, state.FirewallID, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("firewall_id"), firewallID)...)
}

func (r *BucketResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state BucketResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteBucket(ctx, state.ID.ValueString())
	if err != nil {
		if apiErr, ok := err.(*client.APIError); ok {
			if apiErr.StatusCode == 404 {
				return
			}
			if apiErr.StatusCode == 409 {
				resp.Diagnostics.AddError(
					"Bucket not empty",
					fmt.Sprintf("Bucket %q cannot be deleted while it still holds objects. "+
						"Empty the bucket first, then destroy it. (%s)", state.Name.ValueString(), apiErr.Error()),
				)
				return
			}
		}
		resp.Diagnostics.AddError("Error deleting bucket", err.Error())
	}
}

// ImportState imports a bucket by its ID. The secret access key is not
// recoverable on import (it is returned only at creation).
func (r *BucketResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// apply maps an API Bucket response onto the model. The bucket carries no key:
// its two values are the project secrets `secrets` names (ADR-296, ADR-303).
func (r *BucketResource) apply(m *BucketResourceModel, bucket *client.Bucket) {
	m.ID = types.StringValue(bucket.ID)
	setProjectReference(&m.Project, &m.ProjectID, bucket.ProjectID)
	m.Name = types.StringValue(bucket.Name)
	m.Endpoint = types.StringValue(bucket.Endpoint)
	m.Region = types.StringValue(bucket.Region)
	m.Status = types.StringValue(bucket.Status)
	m.PublicRead = types.BoolValue(bucket.PublicRead)
	m.WebsiteEnabled = types.BoolValue(bucket.WebsiteEnabled)
	m.WebsiteIndexDocument = types.StringValue(bucket.WebsiteIndexDocument)
	m.WebsiteErrorDocument = types.StringValue(bucket.WebsiteErrorDocument)
	m.URLSlug = types.StringValue(bucket.URLSlug)
	m.URL = types.StringValue(bucket.URL)
	m.TLSStatus = types.StringValue(bucket.TLSStatus)
	m.TLSReason = types.StringValue(bucket.TLSReason)
	m.TLSNextAttempt = types.StringValue(rfc3339OrEmpty(bucket.TLSNextAttempt))
	m.GlobalAlias = types.StringValue(bucket.GlobalAlias)
	m.Firewall, m.FirewallID = attachedFirewall(bucket.Firewall, m.Firewall, m.FirewallID)
	m.Secrets, _ = types.MapValueFrom(context.Background(), types.StringType, orEmptyMap(bucket.Secrets))
}

// optionalBool sends a flag only when the config states one: an unset
// optional+computed attribute is unknown, and sending false for it would take a
// bucket private that nobody asked to change.
func optionalBool(v types.Bool) *bool {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	out := v.ValueBool()
	return &out
}
