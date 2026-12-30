resource "veyra_project" "billing" {
  slug = "billing"
  name = "Billing"

  policy = jsonencode({
    lifecycle = { default_ttl = "8h", max_ttl = "48h" }
    resources = { quota = { "limits.cpu" = "4", "limits.memory" = "8Gi", pods = 10 } }
  })
}

resource "veyra_application" "worker" {
  project_id = veyra_project.billing.id
  slug       = "worker"
  name       = "Worker"
  repository = "acme/billing"
  image      = "ghcr.io/acme/billing:{commit_sha}"
  deploy     = { port = 8080 }

  policy = jsonencode({
    triggers = {
      branch    = { enabled = true, include = ["feature/**"], exclude = ["feature/draft-*"] }
      scheduled = { enabled = true, cron = "0 1 * * 1-5", branch = "main" }
    }
    lifecycle = { max_ttl = "24h" }
  })
}
