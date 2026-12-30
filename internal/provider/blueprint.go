package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type blueprint struct{ configured }

type blueprintModel struct {
	ID            types.String         `tfsdk:"id"`
	ProjectID     types.String         `tfsdk:"project_id"`
	ApplicationID types.String         `tfsdk:"application_id"`
	Slug          types.String         `tfsdk:"slug"`
	Name          types.String         `tfsdk:"name"`
	Definition    jsontypes.Normalized `tfsdk:"definition"`
	Default       types.Bool           `tfsdk:"default"`
	Version       types.Int64          `tfsdk:"version"`
}

type blueprintAnswer struct {
	ID            string          `json:"id"`
	ProjectID     string          `json:"project_id"`
	ApplicationID string          `json:"application_id"`
	Slug          string          `json:"slug"`
	Name          string          `json:"name"`
	Draft         json.RawMessage `json:"draft"`
	DraftRevision int64           `json:"draft_revision"`
	LatestVersion int64           `json:"latest_version"`
}

func (r *blueprint) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "veyra_blueprint"
}

func (r *blueprint) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A blueprint: the recipe of an environment. Every change of the definition is published as a new version. Environments that exist stay as they are. Blueprints only run in clusters connected through the agent.",
		Attributes: map[string]schema.Attribute{
			"id":             idAttribute,
			"project_id":     schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "The project it is in. **Changing it makes a new blueprint.**"},
			"application_id": schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "The application whose branches and pull requests get these environments. **Changing it makes a new blueprint.**"},
			"slug":           schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "Short name, used by workflows: 1 to 40 lowercase letters, digits and single dashes. **Changing it makes a new blueprint.**"},
			"name":           schema.StringAttribute{Required: true, MarkdownDescription: "Shown in the dashboard."},
			"definition": schema.StringAttribute{Required: true, CustomType: jsontypes.NormalizedType{},
				MarkdownDescription: "Services, stages and variables as JSON, with `jsonencode` or `file`. See the [guide to blueprints](https://registry.terraform.io/providers/ihyamarsdev/veyra/latest/docs/guides/blueprints). In a Terraform string, write `$${{` for Veyra's `${{`."},
			"default": schema.BoolAttribute{Optional: true, Computed: true,
				MarkdownDescription: "`true` makes it the one used when a workflow names none; do that for one blueprint of a project. Leave it out for the others. The first blueprint of a project becomes the default by itself. Veyra only removes the default once no other blueprint is left, so do not let it depend on another one."},
			"version": schema.Int64Attribute{Computed: true, MarkdownDescription: "The version published last."},
		},
	}
}

func (r *blueprint) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var chosen types.Bool
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("default"), &chosen)...)
	if !chosen.IsNull() && !chosen.IsUnknown() && !chosen.ValueBool() {
		resp.Diagnostics.AddAttributeError(path.Root("default"), "default can only be true", "A project always has a default. Set it to true on another blueprint, and leave it out here.")
	}
}

func (r *blueprint) isDefault(ctx context.Context, m *blueprintModel) (types.Bool, error) {
	var p projectAnswer
	err := r.call(ctx, "GET", "/projects/"+m.ProjectID.ValueString(), nil, &p)
	return types.BoolValue(p.DefaultBlueprint != nil && *p.DefaultBlueprint == m.ID.ValueString()), err
}

// publish makes a version of the draft, and the blueprint the default if asked to.
func (r *blueprint) publish(ctx context.Context, m *blueprintModel, revision int64) error {
	var published struct{ Version int64 }
	if err := r.call(ctx, "POST", "/blueprints/"+m.ID.ValueString()+"/publish", map[string]any{"draft_revision": revision, "note": "Terraform"}, &published); err != nil {
		return err
	}
	m.Version = types.Int64Value(published.Version)
	if m.Default.ValueBool() {
		return r.call(ctx, "PUT", "/projects/"+m.ProjectID.ValueString()+"/default-blueprint", map[string]any{"blueprint_id": m.ID.ValueString()}, nil)
	}
	var err error
	m.Default, err = r.isDefault(ctx, m)
	return err
}

func (r *blueprint) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m blueprintModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	body := map[string]any{"slug": m.Slug.ValueString(), "name": m.Name.ValueString(), "application_id": m.ApplicationID.ValueString(), "spec": raw(m.Definition)}
	var a blueprintAnswer
	if err := r.call(ctx, "POST", "/projects/"+m.ProjectID.ValueString()+"/blueprints", body, &a); err != nil {
		resp.Diagnostics.AddError("Cannot create the blueprint", err.Error())
		return
	}
	m.ID = types.StringValue(a.ID)
	if err := r.publish(ctx, &m, a.DraftRevision); err != nil {
		resp.Diagnostics.AddError("Cannot publish the blueprint", err.Error())
		// Nothing uses it yet, and what is left behind would be in the way next time.
		if err := r.call(ctx, "DELETE", "/blueprints/"+a.ID, nil, nil); err != nil {
			resp.Diagnostics.AddWarning("An unpublished blueprint is left in Veyra", fmt.Sprintf("Delete %s there before trying again: %s", a.Slug, err))
		}
		return
	}
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, "definition", a.Draft)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *blueprint) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m blueprintModel
	if resp.Diagnostics.Append(req.State.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	var a blueprintAnswer
	if err := r.call(ctx, "GET", "/blueprints/"+m.ID.ValueString(), nil, &a); hasStatus(err, 404) {
		resp.State.RemoveResource(ctx)
		return
	} else if err != nil {
		resp.Diagnostics.AddError("Cannot read the blueprint", err.Error())
		return
	}
	m.ProjectID, m.ApplicationID = types.StringValue(a.ProjectID), types.StringValue(a.ApplicationID)
	m.Slug, m.Name, m.Version = types.StringValue(a.Slug), types.StringValue(a.Name), types.Int64Value(a.LatestVersion)
	// Environments get the published version; a draft that differs from it is a change too.
	now := a.Draft
	if a.LatestVersion > 0 {
		var latest struct{ Spec json.RawMessage }
		if err := r.call(ctx, "GET", fmt.Sprintf("/blueprints/%s/versions/%d", a.ID, a.LatestVersion), nil, &latest); err != nil {
			resp.Diagnostics.AddError("Cannot read the published version", err.Error())
			return
		}
		if last, _ := resp.Private.GetKey(ctx, "definition"); last == nil || sameJSON(last, a.Draft) {
			now = latest.Spec
		}
	}
	resp.Diagnostics.Append(refresh(ctx, resp.Private, "definition", now, &m.Definition)...)
	var err error
	if m.Default, err = r.isDefault(ctx, &m); err != nil {
		resp.Diagnostics.AddError("Cannot read the project's default", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *blueprint) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m blueprintModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	at := "/blueprints/" + m.ID.ValueString()
	var a blueprintAnswer
	err := r.call(ctx, "GET", at, nil, &a)
	if err == nil {
		err = r.call(ctx, "PUT", at+"/draft", map[string]any{"draft_revision": a.DraftRevision, "name": m.Name.ValueString(), "spec": raw(m.Definition)}, &a)
	}
	if err == nil {
		err = r.publish(ctx, &m, a.DraftRevision)
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot change the blueprint", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, "definition", a.Draft)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *blueprint) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	// The default can only go last. When Terraform removes them all at once, the others are on their way out.
	var err error
	for range 15 {
		err = r.call(ctx, "DELETE", "/blueprints/"+id.ValueString(), nil, nil)
		if !hasStatus(err, 409) {
			break
		}
		if sleep(ctx, time.Second) != nil {
			break
		}
	}
	if err != nil && !hasStatus(err, 404) {
		resp.Diagnostics.AddError("Cannot remove the blueprint", err.Error())
	}
}

func (r *blueprint) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
