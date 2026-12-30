resource "veyra_project" "shop" {
  slug   = "shop"
  name   = "Shop"
  policy = jsonencode({ lifecycle = { max_ttl = "48h" } })
}
