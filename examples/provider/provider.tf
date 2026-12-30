terraform {
  required_providers {
    veyra = {
      source  = "ihyamarsdev/veyra"
      version = "~> 0.1"
    }
  }
}

# The token comes from VEYRA_TOKEN.
provider "veyra" {
  endpoint        = "https://veyra.example.com"
  organization_id = "00000000-0000-0000-0000-000000000000"
}
