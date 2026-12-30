resource "veyra_project" "store" {
  slug = "store"
  name = "Store"
}

resource "veyra_application" "api" {
  project_id = veyra_project.store.id
  slug       = "api"
  name       = "API"
  repository = "acme/store"
  image      = "ghcr.io/acme/store:{commit_sha}"
  deploy     = { port = 8080 }
}

locals {
  database_url = { key = "DATABASE_URL", alias = "services.postgres.connection_url" }
}

resource "veyra_blueprint" "full" {
  project_id     = veyra_project.store.id
  application_id = veyra_application.api.id
  slug           = "full"
  name           = "API, database and migration"
  default        = true

  definition = jsonencode({
    services = [
      {
        type    = "database"
        name    = "postgres"
        engine  = "postgresql"
        version = "17"
        storage = { size = "1Gi" }
      },
      {
        type       = "job"
        name       = "migrate"
        image      = { from = "api" }
        command    = ["/app/migrate", "up"]
        hooks      = ["before_deploy"]
        exclusive  = "postgres"
        timeout    = "5m"
        depends_on = ["postgres"]
        variables  = [local.database_url]
      },
      {
        type       = "container"
        name       = "api"
        image      = { repository = "store" }
        port       = 8080
        exposure   = "public"
        depends_on = ["postgres", "migrate"]
        health     = { readiness = { type = "http", path = "/healthz" } }
        resources = {
          requests = { cpu = "100m", memory = "128Mi" }
          limits   = { cpu = "500m", memory = "512Mi" }
        }
        variables = [
          local.database_url,
          { key = "CALLBACK_URL", value = "$${{ environment.public_url }}/callback" },
          { key = "SESSION_KEY", generated = 32 },
        ]
      },
    ]
    stages = [
      { name = "Infrastructure", services = ["postgres"] },
      { name = "Initialization", services = ["migrate"] },
      { name = "Application", services = ["api"] },
    ]
    lifecycle = { default_ttl = "24h" }
  })
}
