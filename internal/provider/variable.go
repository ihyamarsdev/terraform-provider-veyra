package provider

import (
	"context"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type variable struct{ configured }

type variableModel struct {
	ID            types.String `tfsdk:"id"`
	ProjectID     types.String `tfsdk:"project_id"`
	ApplicationID types.String `tfsdk:"application_id"`
	Key           types.String `tfsdk:"key"`
	Value         types.String `tfsdk:"value"`
	Secret        types.Bool   `tfsdk:"secret"`
}

type variableAnswer struct {
	Key    string  `json:"key"`
	Value  *string `json:"value"`
	Secret bool    `json:"secret"`
}

func (r *variable) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "veyra_variable"
}

func (r *variable) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A variable of a project or an application. It takes effect on the next deployment of each environment. A service in a blueprint only gets the variables the blueprint names.\n\n" +
			"~> The value is kept in Terraform's state, secret or not. Set secrets that may not be there in Veyra itself, or read them from Doppler in the blueprint.",
		Attributes: map[string]schema.Attribute{
			"id":             idAttribute,
			"project_id":     schema.StringAttribute{Optional: true, PlanModifiers: replace, MarkdownDescription: "For every application of the project. Give either this or `application_id`."},
			"application_id": schema.StringAttribute{Optional: true, PlanModifiers: replace, MarkdownDescription: "For one application. It wins over a variable of the project with the same key."},
			"key":            schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "The name the application sees. **Changing it makes a new variable.**"},
			"value":          schema.StringAttribute{Required: true, Sensitive: true, MarkdownDescription: "Hidden in plans, but kept in Terraform's state."},
			"secret":         schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), MarkdownDescription: "`true` keeps Veyra from ever showing it again; `false` unless set. Terraform cannot notice when someone changes it there."},
		},
	}
}

func (r *variable) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m variableModel
	if resp.Diagnostics.Append(req.Config.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	if !m.ProjectID.IsUnknown() && !m.ApplicationID.IsUnknown() && m.ProjectID.IsNull() == m.ApplicationID.IsNull() {
		resp.Diagnostics.AddError("Give either project_id or application_id", "A variable belongs to one project or one application.")
	}
}

// owner is where the variable lives, such as projects/<id>.
func (m *variableModel) owner() string {
	if !m.ProjectID.IsNull() {
		return "projects/" + m.ProjectID.ValueString()
	}
	return "applications/" + m.ApplicationID.ValueString()
}

func (m *variableModel) path() string {
	return "/" + m.owner() + "/variables/" + url.PathEscape(m.Key.ValueString())
}

func (r *variable) find(ctx context.Context, m *variableModel) (*variableAnswer, error) {
	var all []variableAnswer
	if err := r.call(ctx, "GET", "/"+m.owner()+"/variables", nil, &all); err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].Key == m.Key.ValueString() {
			return &all[i], nil
		}
	}
	return nil, nil
}

func (r *variable) put(ctx context.Context, m *variableModel) error {
	return r.call(ctx, "PUT", m.path(), map[string]any{"value": m.Value.ValueString(), "secret": m.Secret.ValueBool()}, nil)
}

func (r *variable) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m variableModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	// Setting one replaces what was there, which nobody would see in the plan.
	there, err := r.find(ctx, &m)
	id := m.owner() + "/" + m.Key.ValueString()
	if err == nil && there != nil {
		resp.Diagnostics.AddError("The variable already exists", "Import it with the ID "+id+", or delete it in Veyra first.")
		return
	}
	if err == nil {
		err = r.put(ctx, &m)
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot set the variable", err.Error())
		return
	}
	m.ID = types.StringValue(id)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *variable) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m variableModel
	if resp.Diagnostics.Append(req.State.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	v, err := r.find(ctx, &m)
	if hasStatus(err, 404) || (err == nil && v == nil) {
		resp.State.RemoveResource(ctx)
		return
	} else if err != nil {
		resp.Diagnostics.AddError("Cannot read the variable", err.Error())
		return
	}
	m.Secret = types.BoolValue(v.Secret)
	if !v.Secret {
		m.Value = types.StringPointerValue(v.Value)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *variable) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m variableModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	if err := r.put(ctx, &m); err != nil {
		resp.Diagnostics.AddError("Cannot change the variable", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *variable) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m variableModel
	if resp.Diagnostics.Append(req.State.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	if err := r.call(ctx, "DELETE", m.path(), nil, nil); err != nil && !hasStatus(err, 404) {
		resp.Diagnostics.AddError("Cannot remove the variable", err.Error())
	}
}

func (r *variable) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	owner := map[string]string{"projects": "project_id", "applications": "application_id"}[parts[0]]
	if len(parts) != 3 || owner == "" {
		resp.Diagnostics.AddError("Not the ID of a variable", "It looks like projects/<project id>/KEY or applications/<application id>/KEY.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(owner), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("key"), parts[2])...)
}
