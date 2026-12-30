---
page_title: "Blueprints"
description: |-
  Services, databases, jobs and variables of an environment.
---

# Blueprints

A blueprint is the recipe of an environment. Its `definition` is JSON; `jsonencode` lets you write it in Terraform. Every field is explained in [Veyra's own guide](https://github.com/ihyamarsdev/veyra/blob/main/docs/blueprints.md); this page shows how it looks here.

## An API with a database and a migration

```terraform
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
```

## What it is made of

| Part | Holds |
|---|---|
| `services` | At most 20: `container`, `job`, and one `database` (PostgreSQL 14 to 17) |
| `stages` | The order. Stages run one after the other, services within one start together unless `depends_on` says otherwise |
| `lifecycle.default_ttl` | How long an environment lasts unless told otherwise |
| `domain` | Templates for the addresses |

## Variables

Every variable has exactly one source:

| Source | Example | Used for |
|---|---|---|
| `value` | `"debug"` | Plain text, which may hold references |
| `alias` | `"services.postgres.connection_url"` | A single reference |
| `generated` | `32` | A random secret, made once per environment |
| `secret_ref` | `{ connection = "application", name = "SMTP_PASSWORD" }` | A variable kept in Veyra, or a secret in Doppler |

A service only gets what the blueprint names. A `veyra_variable` therefore reaches it through a `secret_ref` with `connection = "application"`, whether it is secret or not.

~> **Write `$${{` for Veyra's `${{`.** Terraform would otherwise read it as its own. In a file loaded with `file("blueprint.json")` nothing is doubled.

## Good to know

- **Mistakes stop the apply.** Veyra checks the definition before publishing, and the error lists what to fix. `terraform plan` does not check it.
- **Changes made in the dashboard show up in the plan**, both a saved draft and a published version. Applying puts back what Terraform has, as a new version if needed.
- **What Veyra fills in is not a change.** Leaving out `replicas` does not show up in later plans.
- **Set `default = true` on one blueprint of a project**, and leave it out on the others. Do not let the default depend on another blueprint: Veyra removes it only after the others.
- **Blueprints need a cluster behind an agent.** In a direct cluster, applications run by their own `deploy` settings.
