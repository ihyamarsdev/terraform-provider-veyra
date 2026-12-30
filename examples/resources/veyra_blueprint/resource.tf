resource "veyra_blueprint" "full" {
  project_id     = veyra_project.shop.id
  application_id = veyra_application.web.id
  slug           = "full"
  name           = "Everything"
  default        = true

  definition = jsonencode({
    services = [
      { type = "database", name = "postgres", engine = "postgresql", version = "17", storage = { size = "1Gi" } },
      {
        type       = "container", name = "web", image = { repository = "shop" }, port = 8080, exposure = "public"
        depends_on = ["postgres"]
        variables = [
          { key = "DATABASE_URL", alias = "services.postgres.connection_url" },
          { key = "APP_URL", value = "$${{ environment.public_url }}/" },
        ]
      },
    ]
    stages = [
      { name = "Infrastructure", services = ["postgres"] },
      { name = "Application", services = ["web"] },
    ]
  })
}
