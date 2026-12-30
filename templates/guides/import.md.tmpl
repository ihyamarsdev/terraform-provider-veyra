---
page_title: "Taking over what exists"
description: |-
  From projects made in the dashboard to Terraform.
---

# Taking over what exists

What was made in the dashboard can be brought under Terraform without making it again.

## Finding the IDs

The ID of a project, application or blueprint is in the address of its page in Veyra. For a variable, put its owner and key together:

| Resource | ID |
|---|---|
| `veyra_project` | `<project id>` |
| `veyra_application` | `<application id>` |
| `veyra_blueprint` | `<blueprint id>` |
| `veyra_variable` | `projects/<project id>/KEY` or `applications/<application id>/KEY` |

## Importing

With Terraform 1.5 or newer, or OpenTofu, write import blocks:

```terraform
import {
  to = veyra_project.shop
  id = "00000000-0000-0000-0000-000000000000"
}

import {
  to = veyra_blueprint.preview
  id = "00000000-0000-0000-0000-000000000000"
}
```

Let Terraform write the configuration:

```shell
terraform plan -generate-config-out=generated.tf
```

This writes `generated.tf`, and can still end with errors about `default` and `value`. That is expected. Put them right in the file:

- Take out `default` where it is `false`; only `true` is accepted.
- Fill in `value` of every `veyra_variable`. Terraform leaves out what is sensitive.
- Replace the IDs in `project_id` and `application_id` with references, such as `veyra_project.shop.id`.

Then apply it:

```shell
terraform apply
```

Veyra never shows the value of a secret variable, so this first apply sets it again to what you wrote.

## The first plan

If you write the configuration yourself, the first plan may show a change to `definition` or `policy`, because Veyra has filled in what you left out. Applying it settles that. It publishes a new version only if the blueprint really differs.
