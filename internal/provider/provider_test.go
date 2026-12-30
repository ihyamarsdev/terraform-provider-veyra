package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

var factories = map[string]func() (tfprotov6.ProviderServer, error){"veyra": providerserver.NewProtocol6WithError(New("test")())}

// direct changes Veyra behind Terraform's back.
func direct(t *testing.T, method, path string, body, out any) {
	t.Helper()
	c := &client{http: http.DefaultClient, base: os.Getenv("VEYRA_API_URL"), token: os.Getenv("VEYRA_TOKEN")}
	if err := c.call(context.Background(), method, path, body, out); err != nil {
		t.Fatal(err)
	}
}

func remember(name string, id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		*id = s.RootModule().Resources[name].Primary.ID
		return nil
	}
}

const base = `
resource "veyra_project" "shop" {
  slug   = %q
  name   = "Shop"
  policy = jsonencode({ lifecycle = { max_ttl = "48h" } })
}
resource "veyra_application" "web" {
  project_id = veyra_project.shop.id
  slug       = "web"
  name       = "Web"
  repository = "acme/web"
  image      = "ghcr.io/acme/web:{commit_sha}"
  deploy     = { port = 8080, health_path = "/healthz" }
}
`

func blueprints(slug, tag string) string {
	one := func(name, extra string) string {
		return fmt.Sprintf(`
resource "veyra_blueprint" %[1]q {
  project_id     = veyra_project.shop.id
  application_id = veyra_application.web.id
  slug           = %[1]q
  name           = "Blueprint"
  %[2]s
  definition = jsonencode({
    services = [
      { type = "database", name = "db", engine = "postgresql", version = "17", storage = { size = "1Gi" } },
      { type = "container", name = "web", image = { repository = "web", tag = %[3]q }, port = 8080, exposure = "public", depends_on = ["db"],
        variables = [{ key = "DATABASE_URL", value = "$${{ services.db.connection_url }}?sslmode=disable" }] },
    ]
    stages = [{ name = "Data", services = ["db"] }, { name = "App", services = ["web"] }]
  })
}
`, name, extra, tag)
	}
	return fmt.Sprintf(base, slug) + one("small", "") + one("full", "default = true")
}

func noChanges() resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}
}

func TestAccBlueprint(t *testing.T) {
	t.Parallel()
	var id string
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: factories, Steps: []resource.TestStep{
		{Config: blueprints("bp", "v1"), Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("veyra_blueprint.full", "version", "1"),
			resource.TestCheckResourceAttr("veyra_blueprint.full", "default", "true"),
			remember("veyra_blueprint.full", &id))},
		// What Veyra fills in is not a change, nor is losing the default to another.
		{Config: blueprints("bp", "v1"), ConfigPlanChecks: noChanges(), Check: resource.TestCheckResourceAttr("veyra_blueprint.small", "default", "false")},
		{Config: blueprints("bp", "v2"), Check: resource.TestCheckResourceAttr("veyra_blueprint.full", "version", "2")},
		// A draft saved in the dashboard is noticed, however often Terraform looks, and put right.
		{PreConfig: func() {
			var b blueprintAnswer
			direct(t, "GET", "/blueprints/"+id, nil, &b)
			direct(t, "PUT", "/blueprints/"+id+"/draft", map[string]any{"draft_revision": b.DraftRevision, "spec": map[string]any{}}, nil)
		}, RefreshState: true, ExpectNonEmptyPlan: true},
		{RefreshState: true, ExpectNonEmptyPlan: true},
		{Config: blueprints("bp", "v2"), Check: resource.TestCheckResourceAttr("veyra_blueprint.full", "version", "2")},
		// So is a version published there, even if the draft was put back.
		{PreConfig: func() {
			var b blueprintAnswer
			direct(t, "GET", "/blueprints/"+id, nil, &b)
			ours := b.Draft
			theirs := strings.Replace(string(ours), `"v2"`, `"v9"`, 1)
			direct(t, "PUT", "/blueprints/"+id+"/draft", map[string]any{"draft_revision": b.DraftRevision, "spec": json.RawMessage(theirs)}, &b)
			direct(t, "POST", "/blueprints/"+id+"/publish", map[string]any{"draft_revision": b.DraftRevision}, nil)
			direct(t, "PUT", "/blueprints/"+id+"/draft", map[string]any{"draft_revision": b.DraftRevision, "spec": ours}, nil)
		}, RefreshState: true, ExpectNonEmptyPlan: true},
		{Config: blueprints("bp", "v2"), Check: resource.TestCheckResourceAttr("veyra_blueprint.full", "version", "4")},
		{ResourceName: "veyra_blueprint.full", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"definition"}},
	}})
}

func TestAccUnpublishable(t *testing.T) {
	t.Parallel()
	bad := func(definition string) string {
		return fmt.Sprintf(base, "bad") + `
resource "veyra_blueprint" "b" {
  project_id     = veyra_project.shop.id
  application_id = veyra_application.web.id
  slug           = "b"
  name           = "B"
  definition     = jsonencode(` + definition + `)
}`
	}
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: factories, Steps: []resource.TestStep{
		{Config: bad(`{ services = [], stages = [] }`), ExpectError: regexp.MustCompile("fix the draft first")},
		// The failed one is not in the way.
		{Config: bad(`{ services = [{ type = "container", name = "web", image = { repository = "web" }, port = 80 }], stages = [{ name = "App", services = ["web"] }] }`),
			Check: resource.TestCheckResourceAttr("veyra_blueprint.b", "version", "1")},
	}})
}

func TestAccProjectAndApplication(t *testing.T) {
	t.Parallel()
	changed := `
resource "veyra_project" "shop" {
  slug = "app"
  name = "Store"
}
resource "veyra_application" "web" {
  project_id     = veyra_project.shop.id
  slug           = "web"
  name           = "Web"
  repository     = "acme/web"
  default_branch = "trunk"
  dockerfile     = { image_repository = "ghcr.io/acme/web" }
  deploy         = { port = 9090, replicas = 2, run_as_user = 1000, command = ["serve", "--fast"] }
}`
	var id string
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: factories, Steps: []resource.TestStep{
		{Config: strings.Replace(changed, "dockerfile ", "image = \"x\"\n  dockerfile ", 1), ExpectError: regexp.MustCompile("either image or dockerfile")},
		{Config: fmt.Sprintf(base, "app"), Check: resource.TestCheckResourceAttr("veyra_application.web", "deploy.replicas", "1")},
		{Config: fmt.Sprintf(base, "app"), ConfigPlanChecks: noChanges()},
		{Config: changed, Check: resource.ComposeAggregateTestCheckFunc(
			remember("veyra_project.shop", &id),
			resource.TestCheckNoResourceAttr("veyra_application.web", "image"),
			resource.TestCheckResourceAttr("veyra_application.web", "dockerfile.path", "Dockerfile"),
			resource.TestCheckResourceAttr("veyra_application.web", "deploy.command.1", "--fast"))},
		// Taking the policy out really removed it.
		{Config: changed, ConfigPlanChecks: noChanges(), Check: func(*terraform.State) error {
			var p projectAnswer
			direct(t, "GET", "/projects/"+id, nil, &p)
			if strings.Contains(string(p.Policy), "48h") || strings.Contains(string(p.Policy), "2d") {
				return fmt.Errorf("the policy is still %s", p.Policy)
			}
			return nil
		}},
		{PreConfig: func() { direct(t, "PATCH", "/projects/"+id, map[string]any{"name": "Someone else's"}, nil) }, Config: changed,
			Check: resource.TestCheckResourceAttr("veyra_project.shop", "name", "Store")},
		{ResourceName: "veyra_project.shop", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"policy"}},
		{ResourceName: "veyra_application.web", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"policy"}},
	}})
}

func TestAccVariable(t *testing.T) {
	t.Parallel()
	config := func(value string) string {
		return fmt.Sprintf(base, "vars") + fmt.Sprintf(`
resource "veyra_variable" "mode" {
  project_id = veyra_project.shop.id
  key        = "MODE"
  value      = %q
}
resource "veyra_variable" "key" {
  application_id = veyra_application.web.id
  key            = "API_KEY"
  value          = %[1]q
  secret         = true
}`, value)
	}
	var id string
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: factories, Steps: []resource.TestStep{
		{Config: config("one"), Check: remember("veyra_project.shop", &id)},
		{Config: config("one"), ConfigPlanChecks: noChanges()},
		{Config: config("two"), Check: resource.TestCheckResourceAttr("veyra_variable.key", "value", "two")},
		{PreConfig: func() { direct(t, "DELETE", "/projects/"+id+"/variables/MODE", nil, nil) }, Config: config("two"),
			Check: resource.TestCheckResourceAttr("veyra_variable.mode", "value", "two")},
		{ResourceName: "veyra_variable.mode", ImportState: true, ImportStateVerify: true},
		// One that Terraform did not make is not replaced unseen.
		{PreConfig: func() { direct(t, "PUT", "/projects/"+id+"/variables/OTHER", map[string]any{"value": "theirs"}, nil) },
			Config: config("two") + `
resource "veyra_variable" "other" {
  project_id = veyra_project.shop.id
  key        = "OTHER"
  value      = "ours"
}`, ExpectError: regexp.MustCompile("already exists")},
	}})
}

// What the guides show has to work.
func TestAccGuides(t *testing.T) {
	t.Parallel()
	guides, err := filepath.Glob("../../examples/guides/*/main.tf")
	if err != nil || len(guides) == 0 {
		t.Fatal("no guides", err)
	}
	for _, guide := range guides {
		t.Run(filepath.Base(filepath.Dir(guide)), func(t *testing.T) {
			t.Parallel()
			text, err := os.ReadFile(guide)
			if err != nil {
				t.Fatal(err)
			}
			resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: factories, Steps: []resource.TestStep{{Config: string(text)}}})
		})
	}
}

func TestWaitsWhenAsked(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls++; calls == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"error": {"code": "forbidden", "message": "missing permission project.read"}}`)
	}))
	defer s.Close()
	err := (&client{http: s.Client(), base: s.URL}).call(context.Background(), "GET", "/projects/x", nil, nil)
	if calls != 2 || !hasStatus(err, 403) || !strings.Contains(err.Error(), "missing permission project.read") {
		t.Fatalf("%d calls, %v", calls, err)
	}
}
