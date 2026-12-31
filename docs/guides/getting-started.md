---
page_title: "Getting started"
description: |-
  From a token to a published blueprint.
---

# Getting started

You need a running Veyra 0.2.0 or newer and an organization in it. To try Veyra on your own computer first, see [its guide](https://github.com/ihyamarsdev/veyra/blob/main/docs/getting-started.md).

## 1. Make a token

In Veyra, open **Access → Tokens → Create token** and choose **View, create, change and delete**. Veyra then shows three lines, once. Copy them.

## 2. Tell Terraform where Veyra is

Run those lines in a terminal:

```shell
export VEYRA_API_URL=https://veyra.example.com
export VEYRA_ORGANIZATION_ID=00000000-0000-0000-0000-000000000000
export VEYRA_TOKEN=veyo_...
```

Veyra 0.2.0 shows only the token. There, open `https://veyra.example.com/api/v1/organizations` in the browser where you are signed in; `id` is the ID of the organization.

~> The `veyra` command reads `VEYRA_TOKEN` too, but cannot use this token. Run `unset VEYRA_TOKEN` before using the command, or use another terminal.

Name the provider in `main.tf`:

```terraform
terraform {
  required_providers {
    veyra = {
      source  = "ihyamarsdev/veyra"
      version = "~> 0.1"
    }
  }
}

provider "veyra" {}
```

## 3. Describe a project

```terraform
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
```

`repository` of the application is the one on GitHub. `repository` in the blueprint is the image, as it is called in the cluster's registry. Without a `tag` it uses the commit being deployed.

## 4. Apply it

```shell
terraform init
terraform plan
terraform apply
```

The blueprint is published at once, as version 1. As the first of its project it is also the default, used when a workflow names none.

## 5. Make environments

Before the first one can start, two things happen in Veyra itself:

1. Connect a cluster and add the project to it, on the cluster's page. See [Clusters](https://github.com/ihyamarsdev/veyra/blob/main/docs/clusters.md).
2. Let a workflow deploy, so that pull requests get an environment. See [CI](https://github.com/ihyamarsdev/veyra/blob/main/docs/ci.md).

After that, a change to the blueprint in Terraform is published as a new version. New environments use it; those that exist stay as they are.
