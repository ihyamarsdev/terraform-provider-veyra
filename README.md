# Terraform provider for Veyra

Describes the projects, applications, variables and blueprints of an organization in [Veyra](https://github.com/ihyamarsdev/veyra), with Terraform or OpenTofu. Environments are not in it: branches and pull requests make those, and they end by themselves.

It needs Veyra 0.2.0 or newer.

## Using it

1. In Veyra, make a token under **Access → Tokens**.
2. Set `VEYRA_API_URL`, `VEYRA_TOKEN` and `VEYRA_ORGANIZATION_ID`.
3. Name the provider, and run `terraform init`:

   ```hcl
   terraform {
     required_providers {
       veyra = {
         source  = "ihyamarsdev/veyra"
         version = "~> 0.1"
       }
     }
   }
   ```

   It is not in OpenTofu's own registry. There, write `registry.terraform.io/ihyamarsdev/veyra` as the source.

What each resource takes is in [docs](docs), with examples.

## Good to know

- **Values of variables are kept in Terraform's state**, secret or not. Set secrets that may not be there in Veyra, or read them from Doppler in the blueprint.
- **A cluster behind an agent** must first be given to a project on the cluster's page, so its `cluster_id` cannot be set while the project is being made.
- **Removing** a project or application fails while it has environments.
- **`cluster_id` and `preview_domain`** cannot be emptied from here; taking them out of the configuration leaves them as they are.

## Developing

| Command | Does |
|---|---|
| `scripts/test.sh` | Runs the tests against the published image of Veyra and a throwaway PostgreSQL. Add `tofu` to use OpenTofu. Set `VEYRA_API=../veyra/target/debug/veyra-api` to use a build of your own |
| `go generate` | Writes `docs` from the schemas and examples |

To try a build of your own, run `go build` and point Terraform at this folder in `~/.terraformrc`. There is no `terraform init` with an override.

```hcl
provider_installation {
  dev_overrides { "ihyamarsdev/veyra" = "/path/to/terraform-provider-veyra" }
  direct {}
}
```

A tag such as `v0.1.0` publishes a signed release, which the Terraform Registry picks up.

It needs Go, Docker, `jq`, Python and Terraform or OpenTofu.
