# A second database in a Postgres instance, with an owner role and a credential of its
# own. Only its owner can connect to it.
resource "fpcloud_postgres_database" "gitea" {
  postgres_id = fpcloud_postgres.main.id
  name        = "gitea"
}

# Hand an app the database by referencing its owner URL.
resource "fpcloud_app" "gitea" {
  project_id = fpcloud_project.main.id
  name       = "gitea"
  image      = "gitea/gitea:1.24"

  secret_env = {
    DATABASE_URL = { secret = fpcloud_postgres_database.gitea.secrets["url"] }
  }
}
