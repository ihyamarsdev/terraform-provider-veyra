---
page_title: "Policies"
description: |-
  When environments are made, how long they last and what they may use.
---

# Policies

A policy says when environments are made, how long they last and what they may use. The organization, a project and an application can each have one. Terraform sets those of projects and applications; that of the organization is under **Settings** in Veyra.

```terraform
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
```

Whatever is left out comes from the level above. A project or application cannot raise `max_ttl` or a quota above that level, and cannot turn on a trigger that is off there; schedules are set on each level by itself.

## Triggers

| Field | Unless set | |
|---|---|---|
| `enabled` | `true` | `false` stops everything |
| `triggers.workflow.enabled` | `true` | GitHub workflows and other CI |
| `triggers.manual.enabled` | `true` | By hand |
| `triggers.pull_request.enabled` | `false` | Webhooks for pull requests. Only works once the organization turns it on |
| `triggers.branch` | on, for no branch | `enabled`, with globs in `include` and `exclude`. Excludes add up from every level |
| `triggers.scheduled` | off | `enabled`, `cron` with five fields in UTC, and `branch` |

In globs, `*` stays within one part of a name and `**` crosses slashes: `feature/**` matches `feature/a/b`.

## Time

Durations look like `30m`, `24h` or `7d`.

| Field | Unless set |
|---|---|
| `lifecycle.default_ttl` | `24h` |
| `lifecycle.max_ttl` | `168h` |
| `lifecycle.cleanup_on_expiration` | `true` |
| `lifecycle.cleanup_on_pr_close` | `true` |
| `lifecycle.cleanup_on_branch_delete` | `true` |

## Resources

| Field | Unless set |
|---|---|
| `resources.defaults.requests` | `{ cpu = "100m", memory = "128Mi" }` |
| `resources.defaults.limits` | `{ cpu = "500m", memory = "512Mi" }` |
| `resources.quota` | `requests.cpu` 4, `requests.memory` 8Gi, `limits.cpu` 8, `limits.memory` 16Gi, `pods` 20 |

The keys of a quota have a dot in them, so they need quotes: `"limits.cpu" = "4"`.
