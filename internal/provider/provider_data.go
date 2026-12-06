package provider

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/fogpipe/cloud-cli/pkg/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// providerData is what one configured provider hands its resources and data
// sources: the API client, and the organization a bare project name is looked
// up in. Each provider block, an alias included, has its own.
type providerData struct {
	*client.Client

	// org is the provider's `org`, as written; "" means the credential's own.
	org string

	mu sync.Mutex
	// home is the credential's own organization, read once when first needed.
	home string
}

// projectID resolves a project reference to the project's id. A project's name
// is unique only within its organization, so a reference is resolved in one:
//
//   - `<org>/<project>` names its own;
//   - a bare name is looked up in the provider's `org`, or the credential's
//     own organization when that is unset;
//   - a uuid is the id already, and is taken as it is.
//
// A name is never looked up across organizations: that answered with whichever
// project of the name the credential could see first.
func (d *providerData) projectID(ctx context.Context, ref string) (string, error) {
	if looksLikeUUID(ref) {
		return ref, nil
	}
	org, name, qualified := strings.Cut(ref, "/")
	if qualified && (org == "" || name == "") {
		return "", fmt.Errorf("project %q: write it as <org>/<project>", ref)
	}
	if !qualified {
		name = ref
		var err error
		if org, err = d.projectOrg(ctx); err != nil {
			return "", err
		}
	}
	p, err := d.Client.GetProjectInOrg(ctx, org, name)
	if err != nil {
		return "", err
	}
	return p.ID, nil
}

// projectOrg is the organization a bare project name is looked up in.
func (d *providerData) projectOrg(ctx context.Context) (string, error) {
	if d.org != "" {
		return d.org, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.home == "" {
		me, err := d.Client.GetMe(ctx)
		if err != nil {
			return "", fmt.Errorf("read the credential's organization, to look a project name up in: %w", err)
		}
		if me.Organization == nil {
			return "", fmt.Errorf("the credential belongs to no organization; set the provider's org, or name the project as <org>/<project>")
		}
		d.home = me.Organization.ID
	}
	return d.home, nil
}

// looksLikeUUID reports whether s is spelled as a uuid, which is how an id is
// told from a name: a project name is a DNS label and cannot be one.
func looksLikeUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
				return false
			}
		}
	}
	return true
}

// createProjectID is the id of the project a resource is created in, resolved
// from its `project` as projectID says, with a diagnostic on the attribute when
// it cannot be. A resource held by an organization instead has no project, and
// gets "".
func (d *providerData) createProjectID(ctx context.Context, ref types.String, diags *diag.Diagnostics) string {
	if ref.IsNull() || ref.IsUnknown() || ref.ValueString() == "" {
		return ""
	}
	id, err := d.projectID(ctx, ref.ValueString())
	if err != nil {
		diags.AddAttributeError(path.Root("project"), "Error resolving project",
			fmt.Sprintf("%q could not be resolved to a project: %s", ref.ValueString(), err))
	}
	return id
}
