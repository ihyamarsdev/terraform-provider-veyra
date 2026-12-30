# Terraform provider for Veyra

Describes the projects, applications, variables and blueprints of an organization in [Veyra](https://github.com/ihyamarsdev/veyra), with Terraform or OpenTofu. Environments are not in it: branches and pull requests make those, and they end by themselves.

It needs a Veyra with tokens of an organization, which came after 0.1.0. Neither the provider nor that version has been released yet.

## Trying it

1. In Veyra, make a token under **Access → Tokens**.
2. Build the provider with `go build`, and point Terraform at this folder in `~/.terraformrc` (`~/.tofurc` for OpenTofu):

   ```hcl
   provider_installation {
     dev_overrides { "ihyamarsdev/veyra" = "/path/to/terraform-provider-veyra" }
     direct {}
   }
   ```
3. Set `VEYRA_API_URL`, `VEYRA_TOKEN` and `VEYRA_ORGANIZATION_ID`, and run `terraform plan`. There is no `terraform init` with an override.

What each resource takes is in [docs](docs), with examples.

## Good to know

- **Values of variables are kept in Terraform's state**, secret or not. Set secrets that may not be there in Veyra, or read them from Doppler in the blueprint.
- **A cluster behind an agent** must first be given to a project on the cluster's page, so its `cluster_id` cannot be set while the project is being made.
- **Removing** a project or application fails while it has environments.
- **`cluster_id` and `preview_domain`** cannot be emptied from here; taking them out of the configuration leaves them as they are.

## Developing

| Command | Does |
|---|---|
| `VEYRA_API=../veyra/target/debug/veyra-api scripts/test.sh` | Runs the tests against a real Veyra API and a throwaway PostgreSQL. Add `tofu` to use OpenTofu |
| `go generate` | Writes `docs` from the schemas and examples |

It needs Go, Docker, `jq`, Python and Terraform or OpenTofu.
