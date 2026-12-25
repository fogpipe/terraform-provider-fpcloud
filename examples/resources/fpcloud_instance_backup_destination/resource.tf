# Static-key S3-compatible store (Cloudflare R2, Backblaze B2, Hetzner, Garage)
resource "fpcloud_instance_backup_destination" "r2" {
  instance_id       = fpcloud_instance.main.id
  provider_type     = "s3"
  endpoint          = "https://<account-id>.r2.cloudflarestorage.com"
  region            = "auto"
  bucket            = "my-db-backups"
  access_key_id     = var.r2_access_key_id
  secret_access_key = var.r2_secret_access_key
  schedule          = "0 4 * * *" # optional; omit for on-demand only
  flat_layout       = true        # write dumps at the bucket root instead of <project>/<instance>/
}

# Keyless AWS (IAM role assumed via web identity)
resource "fpcloud_instance_backup_destination" "aws" {
  instance_id   = fpcloud_instance.main.id
  provider_type = "aws"
  bucket        = "my-db-backups"
  region        = "eu-central-1"
  role_arn      = "arn:aws:iam::123456789012:role/fpcloud-backup"
}
