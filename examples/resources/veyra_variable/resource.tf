resource "veyra_variable" "log_level" {
  application_id = veyra_application.web.id
  key            = "LOG_LEVEL"
  value          = "debug"
}
