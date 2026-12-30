resource "veyra_application" "web" {
  project_id = veyra_project.shop.id
  slug       = "web"
  name       = "Web"
  repository = "acme/shop"
  image      = "ghcr.io/acme/shop:{commit_sha}"
  deploy     = { port = 8080, health_path = "/healthz" }
}
