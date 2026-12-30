resource "veyra_project" "shop" {
  slug = "shop"
  name = "Shop"
}

resource "veyra_application" "web" {
  project_id = veyra_project.shop.id
  slug       = "web"
  name       = "Web"
  repository = "acme/shop"
  image      = "ghcr.io/acme/shop:{commit_sha}"
  deploy     = { port = 8080, health_path = "/healthz" }
}

resource "veyra_variable" "log_level" {
  application_id = veyra_application.web.id
  key            = "LOG_LEVEL"
  value          = "debug"
}

resource "veyra_blueprint" "preview" {
  project_id     = veyra_project.shop.id
  application_id = veyra_application.web.id
  slug           = "preview"
  name           = "Preview"

  definition = jsonencode({
    services = [
      {
        type      = "container"
        name      = "web"
        image     = { repository = "shop" }
        port      = 8080
        exposure  = "public"
        variables = [{ key = "LOG_LEVEL", secret_ref = { connection = "application", name = "LOG_LEVEL" } }]
      },
    ]
    stages = [{ name = "Application", services = ["web"] }]
  })
}
