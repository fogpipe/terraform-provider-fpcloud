package provider_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccPostgresBackupDestinationResource(t *testing.T) {
	proj := accName("bdst")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// s3 is the one provider type whose required fields need no
				// real cloud account — the server validates shape, not reach.
				Config: fmt.Sprintf(`
resource "fpcloud_project" "test" {
  name = %q
}

resource "fpcloud_postgres" "test" {
  project    = fpcloud_project.test.id
  name       = "backupdb"
}

resource "fpcloud_postgres_backup_destination" "test" {
  postgres_id       = fpcloud_postgres.test.id
  provider_type     = "s3"
  bucket            = "tfa-backups"
  endpoint          = "https://s3.example.com"
  access_key_id     = "AKIAEXAMPLE"
  secret_access_key = "not-a-real-secret"
}
`, proj),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("fpcloud_postgres_backup_destination.test", "id"),
					resource.TestCheckResourceAttr("fpcloud_postgres_backup_destination.test", "enabled", "true"),
					resource.TestCheckResourceAttr("fpcloud_postgres_backup_destination.test", "subject", ""),
				),
			},
			{
				Config: fmt.Sprintf(`
resource "fpcloud_project" "test" {
  name = %q
}

resource "fpcloud_postgres" "test" {
  project    = fpcloud_project.test.id
  name       = "backupdb"
}

resource "fpcloud_postgres_backup_destination" "test" {
  postgres_id   = fpcloud_postgres.test.id
  provider_type = "aws"
  bucket        = "tfa-backups"
  region        = "eu-north-1"
  role_arn      = "arn:aws:iam::123456789012:role/tfa-backup"
}
`, proj),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("fpcloud_postgres_backup_destination.test", "subject",
						regexp.MustCompile(`^backup:[^/]+/[0-9a-f-]{36}/[0-9a-f-]{36}$`)),
				),
			},
			{
				// The destination is imported by its instance's id — a Postgres instance
				// has at most one, and that id is also this resource's (#89).
				// secret_access_key is write-only: the API never returns it, so
				// it imports as null and the first apply re-sends it.
				ResourceName:            "fpcloud_postgres_backup_destination.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret_access_key"},
			},
		},
	})
}
