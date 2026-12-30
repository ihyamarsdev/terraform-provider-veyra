package provider

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type application struct{ configured }

type applicationModel struct {
	ID            types.String         `tfsdk:"id"`
	ProjectID     types.String         `tfsdk:"project_id"`
	Slug          types.String         `tfsdk:"slug"`
	Name          types.String         `tfsdk:"name"`
	Repository    types.String         `tfsdk:"repository"`
	DefaultBranch types.String         `tfsdk:"default_branch"`
	Image         types.String         `tfsdk:"image"`
	Dockerfile    *dockerfileModel     `tfsdk:"dockerfile"`
	Deploy        *deployModel         `tfsdk:"deploy"`
	PreviewDomain types.String         `tfsdk:"preview_domain"`
	ClusterID     types.String         `tfsdk:"cluster_id"`
	Policy        jsontypes.Normalized `tfsdk:"policy"`
}

type dockerfileModel struct {
	Path             types.String `tfsdk:"path"`
	Context          types.String `tfsdk:"context"`
	ImageRepository  types.String `tfsdk:"image_repository"`
	InsecureRegistry types.Bool   `tfsdk:"insecure_registry"`
}

type deployModel struct {
	Port       types.Int64    `tfsdk:"port"`
	Replicas   types.Int64    `tfsdk:"replicas"`
	HealthPath types.String   `tfsdk:"health_path"`
	RunAsUser  types.Int64    `tfsdk:"run_as_user"`
	Command    []types.String `tfsdk:"command"`
}

type build struct {
	Type             string `json:"type"`
	Image            string `json:"image,omitempty"`
	Dockerfile       string `json:"dockerfile,omitempty"`
	Context          string `json:"context,omitempty"`
	ImageRepository  string `json:"image_repository,omitempty"`
	InsecureRegistry bool   `json:"insecure_registry,omitempty"`
}

type deploy struct {
	Port       int64    `json:"port"`
	Replicas   int64    `json:"replicas"`
	HealthPath *string  `json:"health_path"`
	RunAsUser  *int64   `json:"run_as_user"`
	Command    []string `json:"command"`
}

type applicationAnswer struct {
	ID            string          `json:"id"`
	ProjectID     string          `json:"project_id"`
	Slug          string          `json:"slug"`
	Name          string          `json:"name"`
	Repository    string          `json:"repository"`
	DefaultBranch string          `json:"default_branch"`
	Build         build           `json:"build"`
	Deploy        deploy          `json:"deploy"`
	PreviewDomain *string         `json:"preview_domain"`
	ClusterID     *string         `json:"cluster_id"`
	Policy        json.RawMessage `json:"policy"`
}

func (r *application) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "veyra_application"
}

func (r *application) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An application: a repository on GitHub and how to run it. Changes apply to the next deployment of each environment. Veyra refuses to remove one that still has environments or blueprints. " +
			"A login for a private registry is set in Veyra itself.",
		Attributes: map[string]schema.Attribute{
			"id":             idAttribute,
			"project_id":     schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "The project it is in. **Changing it makes a new application.**"},
			"slug":           schema.StringAttribute{Required: true, PlanModifiers: replace, MarkdownDescription: "Short name, used by workflows: 1 to 40 lowercase letters, digits and single dashes. **Changing it makes a new application.**"},
			"name":           schema.StringAttribute{Required: true, MarkdownDescription: "Shown in the dashboard."},
			"repository":     schema.StringAttribute{Required: true, MarkdownDescription: "`owner/name` on GitHub."},
			"default_branch": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("main"), MarkdownDescription: "`main` unless set."},
			"image":          schema.StringAttribute{Optional: true, MarkdownDescription: "An image built elsewhere. `{commit_sha}` is replaced. Give either this or `dockerfile`."},
			"dockerfile": schema.SingleNestedAttribute{Optional: true, MarkdownDescription: "Lets Veyra build the image. Only in clusters without an agent. Give either this or `image`.", Attributes: map[string]schema.Attribute{
				"path":              schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("Dockerfile"), MarkdownDescription: "The Dockerfile in the repository; `Dockerfile` unless set."},
				"context":           schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString(""), MarkdownDescription: "A folder in the repository; its root unless set."},
				"image_repository":  schema.StringAttribute{Required: true, MarkdownDescription: "Where the image goes, such as `ghcr.io/acme/shop`."},
				"insecure_registry": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), MarkdownDescription: "Push over plain HTTP, for a registry inside a private network."},
			}},
			"deploy": schema.SingleNestedAttribute{Required: true, MarkdownDescription: "How it runs when no blueprint is used.", Attributes: map[string]schema.Attribute{
				"port":        schema.Int64Attribute{Required: true, MarkdownDescription: "The port the application listens on."},
				"replicas":    schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(1), MarkdownDescription: "1 to 50; `1` unless set."},
				"health_path": schema.StringAttribute{Optional: true, MarkdownDescription: "A path that starts with `/`. It must answer 2xx or 3xx. Without it a TCP connection is enough."},
				"run_as_user": schema.Int64Attribute{Optional: true, MarkdownDescription: "Needed if the image does not give its user as a number."},
				"command":     schema.ListAttribute{Optional: true, ElementType: types.StringType, MarkdownDescription: "Replaces the command of the image: a list of words, not one sentence."},
			}},
			"preview_domain": schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: stable, MarkdownDescription: "Must lie under the cluster's preview domain. Taking it out of the configuration leaves it as it is."},
			"cluster_id":     clusterIDAttribute,
			"policy":         policyAttribute,
		},
	}
}

func (r *application) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var image types.String
	var dockerfile types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("image"), &image)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("dockerfile"), &dockerfile)...)
	if !image.IsUnknown() && !dockerfile.IsUnknown() && image.IsNull() == dockerfile.IsNull() {
		resp.Diagnostics.AddError("Give either image or dockerfile", "An application runs an image built elsewhere, or one that Veyra builds from a Dockerfile.")
	}
}

func (m *applicationModel) body() map[string]any {
	b := build{Type: "image", Image: m.Image.ValueString()}
	if d := m.Dockerfile; d != nil {
		b = build{Type: "dockerfile", Dockerfile: d.Path.ValueString(), Context: d.Context.ValueString(), ImageRepository: d.ImageRepository.ValueString(), InsecureRegistry: d.InsecureRegistry.ValueBool()}
	}
	command := []string{}
	for _, word := range m.Deploy.Command {
		command = append(command, word.ValueString())
	}
	return map[string]any{
		"name": m.Name.ValueString(), "repository": m.Repository.ValueString(), "default_branch": m.DefaultBranch.ValueString(), "build": b,
		"deploy":         deploy{m.Deploy.Port.ValueInt64(), m.Deploy.Replicas.ValueInt64(), known(m.Deploy.HealthPath), m.Deploy.RunAsUser.ValueInt64Pointer(), command},
		"preview_domain": known(m.PreviewDomain), "cluster_id": known(m.ClusterID), "policy": orEmpty(m.Policy),
	}
}

func (r *application) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m applicationModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	body := m.body()
	body["slug"] = m.Slug.ValueString()
	var a applicationAnswer
	if err := r.call(ctx, "POST", "/projects/"+m.ProjectID.ValueString()+"/applications", body, &a); err != nil {
		resp.Diagnostics.AddError("Cannot create the application", err.Error())
		return
	}
	m.ID, m.ClusterID, m.PreviewDomain = types.StringValue(a.ID), types.StringPointerValue(a.ClusterID), types.StringPointerValue(a.PreviewDomain)
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, "policy", a.Policy)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *application) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m applicationModel
	if resp.Diagnostics.Append(req.State.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	var a applicationAnswer
	if err := r.call(ctx, "GET", "/applications/"+m.ID.ValueString(), nil, &a); hasStatus(err, 404) {
		resp.State.RemoveResource(ctx)
		return
	} else if err != nil {
		resp.Diagnostics.AddError("Cannot read the application", err.Error())
		return
	}
	m.ProjectID, m.Slug, m.Name = types.StringValue(a.ProjectID), types.StringValue(a.Slug), types.StringValue(a.Name)
	m.Repository, m.DefaultBranch = types.StringValue(a.Repository), types.StringValue(a.DefaultBranch)
	m.PreviewDomain, m.ClusterID = types.StringPointerValue(a.PreviewDomain), types.StringPointerValue(a.ClusterID)
	m.Image, m.Dockerfile = types.StringNull(), nil
	if a.Build.Type == "image" {
		m.Image = types.StringValue(a.Build.Image)
	} else {
		m.Dockerfile = &dockerfileModel{types.StringValue(a.Build.Dockerfile), types.StringValue(a.Build.Context), types.StringValue(a.Build.ImageRepository), types.BoolValue(a.Build.InsecureRegistry)}
	}
	// An empty command may have been written as [] or left out; Veyra does not tell them apart.
	var command []types.String
	if m.Deploy != nil && len(m.Deploy.Command) == 0 {
		command = m.Deploy.Command
	}
	for _, word := range a.Deploy.Command {
		command = append(command, types.StringValue(word))
	}
	m.Deploy = &deployModel{types.Int64Value(a.Deploy.Port), types.Int64Value(a.Deploy.Replicas), types.StringPointerValue(a.Deploy.HealthPath), types.Int64PointerValue(a.Deploy.RunAsUser), command}
	resp.Diagnostics.Append(refresh(ctx, resp.Private, "policy", a.Policy, &m.Policy)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *application) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m applicationModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	var a applicationAnswer
	if err := r.call(ctx, "PATCH", "/applications/"+m.ID.ValueString(), m.body(), &a); err != nil {
		resp.Diagnostics.AddError("Cannot change the application", err.Error())
		return
	}
	m.ClusterID, m.PreviewDomain = types.StringPointerValue(a.ClusterID), types.StringPointerValue(a.PreviewDomain)
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, "policy", a.Policy)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *application) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if err := r.call(ctx, "DELETE", "/applications/"+id.ValueString(), nil, nil); err != nil && !hasStatus(err, 404) {
		resp.Diagnostics.AddError("Cannot remove the application", err.Error())
	}
}

func (r *application) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
