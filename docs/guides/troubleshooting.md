---
page_title: "Troubleshooting"
description: |-
  Limits of the provider, and what its messages mean.
---

# Troubleshooting

## Messages

| Message | What to do |
|---|---|
| `Missing token`, `Missing endpoint`, `Missing organization_id` | Set the argument, or its [environment variable](https://registry.terraform.io/providers/ihyamarsdev/veyra/latest/docs#authentication) |
| `Veyra answered 401` | The token is wrong, has ended or was revoked. Make another |
| `Veyra answered 403: missing permission …` | The token may not do this. Permissions cannot be added to a token, so make another |
| `Veyra answered 404` | It does not exist, or belongs to another organization. Veyra does not say which. Check `organization_id` |
| `Veyra answered 404: cluster not found` | The cluster is behind an agent and was not given to the project. See below |
| `Veyra answered 409` while removing | There are still environments, or a blueprint uses the application. Delete those first |
| `fix the draft first` | The definition of a blueprint has mistakes, which are listed after it |
| `The variable already exists` | Import it with the ID in the message, or delete it in Veyra |
| `did not answer with what Veyra would` | `endpoint` points at something else, such as a sign-in page in front of Veyra |

Veyra allows 600 requests a minute per address unless set otherwise. When there are more, the provider waits and goes on, so a large plan can pause for a minute.

## Limits

- **Values of variables are kept in Terraform's state**, secret or not. Protect the state, or set such secrets in Veyra or Doppler and only name them in the blueprint with `secret_ref`.
- **A secret changed in Veyra is not noticed**, because Veyra never shows it.
- **`cluster_id` and `preview_domain` cannot be emptied.** Taking them out of the configuration leaves them as they are.
- **A cluster behind an agent** has to be given to a project on the cluster's page, after the project is made. Leave `cluster_id` out while creating the project, and set it afterwards if you need it.
- **A login for a private registry** is set on the application in Veyra.
- **Variables of the whole organization** are set in Veyra.

## Seeing more

```shell
TF_LOG=DEBUG terraform plan
```

Read it through before you share it.
