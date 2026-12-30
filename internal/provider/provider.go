// Package provider lets Terraform describe the projects of an organization in Veyra.
package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type veyra struct{ version string }

func New(version string) func() provider.Provider {
	return func() provider.Provider { return &veyra{version} }
}

func (p *veyra) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName, resp.Version = "veyra", p.version
}

func (p *veyra) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Describes the projects, applications, variables and blueprints of an organization in [Veyra](https://github.com/ihyamarsdev/veyra).",
		Attributes: map[string]schema.Attribute{
			"endpoint":        schema.StringAttribute{Optional: true, MarkdownDescription: "Where Veyra is, such as `https://veyra.example.com`. Or set `VEYRA_API_URL`."},
			"token":           schema.StringAttribute{Optional: true, Sensitive: true, MarkdownDescription: "A token of the organization, made in Veyra under **Access → Tokens**. Better set as `VEYRA_TOKEN`."},
			"organization_id": schema.StringAttribute{Optional: true, MarkdownDescription: "The organization the token belongs to. Or set `VEYRA_ORGANIZATION_ID`."},
		},
	}
}

func (p *veyra) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	setting := func(name, variable string) string {
		var v types.String
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(name), &v)...)
		if v.IsUnknown() {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Not known yet", "The provider needs "+name+" before anything is applied. Give it a value that does not come from another resource, or set "+variable+".")
			return ""
		}
		value := v.ValueString()
		if v.IsNull() {
			value = os.Getenv(variable)
		}
		if value == "" {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Missing "+name, "Set "+name+" in the provider block, or "+variable+" in the environment.")
		}
		return value
	}
	c := &client{
		http:         &http.Client{Timeout: time.Minute},
		base:         strings.TrimRight(setting("endpoint", "VEYRA_API_URL"), "/"),
		token:        setting("token", "VEYRA_TOKEN"),
		organization: setting("organization_id", "VEYRA_ORGANIZATION_ID"),
		agent:        "terraform-provider-veyra/" + p.version,
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if u, err := url.Parse(c.base); err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		resp.Diagnostics.AddAttributeError(path.Root("endpoint"), "Not an address", "endpoint must look like https://veyra.example.com.")
		return
	}
	resp.ResourceData = c
}

func (p *veyra) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		func() resource.Resource { return &project{} },
		func() resource.Resource { return &application{} },
		func() resource.Resource { return &variable{} },
		func() resource.Resource { return &blueprint{} },
	}
}

func (p *veyra) DataSources(context.Context) []func() datasource.DataSource { return nil }

// configured is embedded by every resource to receive the client.
type configured struct{ *client }

func (r *configured) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	// Nil while Terraform only validates.
	if c, ok := req.ProviderData.(*client); ok {
		r.client = c
	}
}

// Veyra fills in what a definition leaves out, so its answer never equals what was written. Its answer to the
// last write is kept in private state: as long as that is what it still has, nothing changed.
type privateState interface {
	GetKey(context.Context, string) ([]byte, diag.Diagnostics)
	SetKey(context.Context, string, []byte) diag.Diagnostics
}

// refresh gives the value to keep in the state: the one held, or what Veyra has now if someone changed it there.
func refresh(ctx context.Context, private privateState, key string, now json.RawMessage, held *jsontypes.Normalized) diag.Diagnostics {
	last, diags := private.GetKey(ctx, key)
	if last != nil && sameJSON(last, now) {
		return diags
	}
	*held = jsontypes.NewNormalizedValue(string(now))
	// Only after an import. Otherwise the last write must stay known, or the next refresh would take this for it.
	if last == nil {
		diags.Append(private.SetKey(ctx, key, now)...)
	}
	return diags
}

func sameJSON(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// raw is the JSON to send: nothing if it is not set.
func raw(v jsontypes.Normalized) json.RawMessage {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	return json.RawMessage(v.ValueString())
}

// orEmpty is for updates, where leaving a policy out would keep the old one.
func orEmpty(v jsontypes.Normalized) json.RawMessage {
	if r := raw(v); r != nil {
		return r
	}
	return json.RawMessage("{}")
}

// known is nil for null and unknown alike.
func known(v types.String) *string {
	if v.IsUnknown() {
		return nil
	}
	return v.ValueStringPointer()
}
