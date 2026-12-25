package provider

import (
	"context"
	"os"

	"github.com/fogpipe/cloud-cli/pkg/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ provider.Provider = &FogpipeProvider{}

// FogpipeProvider defines the provider implementation.
type FogpipeProvider struct {
	version string
}

// FogpipeProviderModel describes the provider data model.
type FogpipeProviderModel struct {
	APIKey types.String `tfsdk:"api_key"`
	APIURL types.String `tfsdk:"api_url"`
	Org    types.String `tfsdk:"org"`
}

// New returns a function that creates a new FogpipeProvider instance.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &FogpipeProvider{version: version}
	}
}

func (p *FogpipeProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "fpcloud"
	resp.Version = p.version
}

func (p *FogpipeProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The Fogpipe provider manages resources on the Fogpipe PaaS platform. Guides for every capability are at https://cloud.fogpipe.com/llms.txt.",
		Attributes: map[string]schema.Attribute{
			"api_key": schema.StringAttribute{
				Description: "API key for Fogpipe. Can also be set via the FPCLOUD_API_KEY environment variable, or inherited from the fpcloud CLI login — an API key in the fpcloud config.yaml (the nearest .fpcloud/ at or above the working directory, else ~/.fpcloud), or the OIDC token from `fpcloud login` via `fpcloud get-token` (requires the fpcloud CLI on PATH).",
				Optional:    true,
				Sensitive:   true,
			},
			"api_url": schema.StringAttribute{
				Description: "API URL for Fogpipe. Defaults to https://api.cloud.fogpipe.com. Can also be set via the FPCLOUD_API_URL environment variable, or inherited from the fpcloud CLI config.",
				Optional:    true,
			},
			"org": schema.StringAttribute{
				Description: "The organization a project named by its name alone is looked up in: its short id, id or name. A project's name is unique only within its organization, so `project = \"web\"` means the project called web in this one. Defaults to the organization of the credential. A project can also be named as `<org>/<project>`, or by its id, whatever this says.",
				Optional:    true,
			},
		},
	}
}

func (p *FogpipeProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config FogpipeProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The CLI's config.yaml is the lowest-priority credential source,
	// so `fpcloud login` doubles as the provider's default credentials — the
	// AWS/GCP model (env var wins, CLI config file is the login-based fallback).
	cli := loadCLIConfig()

	// Resolve the credential: config > env var > the pod's identity token >
	// CLI config key > CLI OIDC login. Inside an app's pod there is no config
	// file and no browser, and the token (exchanged per request by the client,
	// ADR-285) is what the pod has; a key set on purpose still wins. The last
	// step delegates to `fpcloud get-token`, so the default login
	// (`fpcloud login`) works with nothing in HCL or env — bare `tofu apply`,
	// the AWS/GCP way.
	apiKey := ""
	if !config.APIKey.IsNull() && !config.APIKey.IsUnknown() {
		apiKey = config.APIKey.ValueString()
	}
	if apiKey == "" {
		apiKey = client.EnvAPIKey()
	}
	identityTokenFile := ""
	if apiKey == "" {
		identityTokenFile = client.IdentityTokenFile()
	}
	if apiKey == "" && identityTokenFile == "" {
		apiKey = cli.APIKey
	}
	if apiKey == "" && identityTokenFile == "" {
		apiKey = cliOIDCToken()
	}
	if apiKey == "" && identityTokenFile == "" {
		resp.Diagnostics.AddError(
			"Missing credentials",
			"The provider found no credentials. Log in with the fpcloud CLI (`fpcloud login`), set FPCLOUD_API_KEY, or set api_key in the provider configuration.",
		)
		return
	}

	// Resolve API URL: config > env var > CLI config > default
	apiURL := "https://api.cloud.fogpipe.com"
	if cli.APIURL != "" {
		apiURL = cli.APIURL
	}
	if envURL := os.Getenv("FPCLOUD_API_URL"); envURL != "" {
		apiURL = envURL
	}
	if !config.APIURL.IsNull() && !config.APIURL.IsUnknown() {
		apiURL = config.APIURL.ValueString()
	}

	c := client.New(apiURL, apiKey)
	if apiKey == "" {
		c = client.NewWithPodIdentity(apiURL, identityTokenFile)
	}
	c.Product = "terraform-provider-fpcloud/" + p.version
	data := &providerData{Client: c}
	if !config.Org.IsNull() && !config.Org.IsUnknown() {
		data.org = config.Org.ValueString()
	}
	resp.DataSourceData = data
	resp.ResourceData = data
}

func (p *FogpipeProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewProjectResource,
		NewOIDCFederationResource,
		NewAppResource,
		NewInstanceResource,
		NewInstanceBackupDestinationResource,
		NewDatabaseSubscriptionResource,
		NewInstanceDatabaseResource,
		NewBucketResource,
		NewBucketKeyResource,
		NewBucketDomainResource,
		NewBucketLifecycleRuleResource,
		NewBucketCORSResource,
		NewDomainResource,
		NewWebhookResource,
		NewServiceAccountResource,
		NewServiceAccountKeyResource,
		NewIAMBindingResource,
		NewBillingBudgetResource,
		NewSecretResource,
		NewRegistryRetentionPolicyResource,
		NewRegistryVisibilityResource,
		NewJobResource,
		NewRunnerResource,
		NewFirewallResource,
	}
}

func (p *FogpipeProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewOrgDataSource,
		NewProjectDataSource,
		NewAppDataSource,
		NewInstanceDataSource,
		NewTemplateDataSource,
	}
}
