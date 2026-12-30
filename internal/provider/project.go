package provider

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type project struct{ configured }

type projectModel struct {
	ID        types.String         `tfsdk:"id"`
	Slug      types.String         `tfsdk:"slug"`
	Name      types.String         `tfsdk:"name"`
	ClusterID types.String         `tfsdk:"cluster_id"`
	Policy    jsontypes.Normalized `tfsdk:"policy"`
}

type projectAnswer struct {
	ID               string          `json:"id"`
	Slug             string          `json:"slug"`
	Name             string          `json:"name"`
	ClusterID        *string         `json:"cluster_id"`
	Policy           json.RawMessage `json:"policy"`
	DefaultBlueprint *string         `json:"default_blueprint_id"`
}

var (
	stable  = []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	replace = []planmodifier.String{stringplanmodifier.RequiresReplace()}

	idAttribute        = schema.StringAttribute{Computed: true, PlanModifiers: stable, MarkdownDescription: "Given by Veyra."}
	clusterIDAttribute = schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: stable,
		MarkdownDescription: "The cluster to use. Taking it out of the configuration leaves it as it is. A cluster behind an agent must first be given to the project, on the cluster's page in Veyra."}
	policyAttribute = schema.StringAttribute{Optional: true, CustomType: jsontypes.NormalizedType{},
		MarkdownDescription: "Rules as JSON, with `jsonencode`: triggers, time limits and resources. See the [guide to policies](https://registry.terraform.io/providers/ihyamarsdev/veyra/latest/docs/guides/policies). Taking it out of the configuration removes the rules."}
)

func (r *project) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "veyra_project"
}

func (r *project) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A project: applications that share rules and people. Veyra refuses to remove one that still has environments.",
		Attributes: map[string]schema.Attribute{
			"id":         idAttribute,
			"slug":       schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "Short name, used by workflows and in namespaces: 1 to 40 lowercase letters, digits and single dashes. **Changing it makes a new project.**"},
			"name":       schema.StringAttribute{Required: true, MarkdownDescription: "Shown in the dashboard."},
			"cluster_id": clusterIDAttribute,
			"policy":     policyAttribute,
		},
	}
}

func (r *project) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m projectModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	body := map[string]any{"organization_id": r.organization, "slug": m.Slug.ValueString(), "name": m.Name.ValueString(), "cluster_id": known(m.ClusterID), "policy": orEmpty(m.Policy)}
	var a projectAnswer
	if err := r.call(ctx, "POST", "/projects", body, &a); err != nil {
		resp.Diagnostics.AddError("Cannot create the project", err.Error())
		return
	}
	m.ID, m.ClusterID = types.StringValue(a.ID), types.StringPointerValue(a.ClusterID)
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, "policy", a.Policy)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *project) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m projectModel
	if resp.Diagnostics.Append(req.State.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	var a projectAnswer
	if err := r.call(ctx, "GET", "/projects/"+m.ID.ValueString(), nil, &a); hasStatus(err, 404) {
		resp.State.RemoveResource(ctx)
		return
	} else if err != nil {
		resp.Diagnostics.AddError("Cannot read the project", err.Error())
		return
	}
	m.Slug, m.Name, m.ClusterID = types.StringValue(a.Slug), types.StringValue(a.Name), types.StringPointerValue(a.ClusterID)
	resp.Diagnostics.Append(refresh(ctx, resp.Private, "policy", a.Policy, &m.Policy)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *project) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m projectModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	body := map[string]any{"name": m.Name.ValueString(), "cluster_id": known(m.ClusterID), "policy": orEmpty(m.Policy)}
	var a projectAnswer
	if err := r.call(ctx, "PATCH", "/projects/"+m.ID.ValueString(), body, &a); err != nil {
		resp.Diagnostics.AddError("Cannot change the project", err.Error())
		return
	}
	m.ClusterID = types.StringPointerValue(a.ClusterID)
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, "policy", a.Policy)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *project) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if err := r.call(ctx, "DELETE", "/projects/"+id.ValueString(), nil, nil); err != nil && !hasStatus(err, 404) {
		resp.Diagnostics.AddError("Cannot remove the project", err.Error())
	}
}

func (r *project) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
