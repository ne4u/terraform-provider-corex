package resources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ne4u/terraform-provider-corex/internal/client"
)

var _ resource.Resource = &VectorSourcesResource{}
var _ resource.ResourceWithImportState = &VectorSourcesResource{}

// vectorSourcesID is the fixed identifier of the singleton.
const vectorSourcesID = 1

// VectorSourcesResource defines the corex_vector_sources resource (singleton).
//
// coreX derives the active log sources from enabled sinks: a source is on
// exactly when at least one enabled corex_vector_sink uses it, and there is
// no API to set sources directly. This resource therefore records the
// intended sources and warns, after apply, about any source whose actual
// state differs. It never changes coreX itself. Put it after the sinks
// (depends_on) so the check sees them.
type VectorSourcesResource struct {
	cli *client.Client
}

func NewVectorSourcesResource() resource.Resource {
	return &VectorSourcesResource{}
}

type vectorSourcesModel struct {
	ID    types.Int64 `tfsdk:"id"`
	Corex types.Bool  `tfsdk:"corex"`
	Waf   types.Bool  `tfsdk:"waf"`
	Mcp   types.Bool  `tfsdk:"mcp"`
}

func (r *VectorSourcesResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vector_sources"
}

func (r *VectorSourcesResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages Vector log source selection in coreX Manager (singleton).",
		Attributes: map[string]schema.Attribute{
			"id":    idAttr(),
			"corex": boolAttr("Enable the coreX (HAProxy) log source.", false),
			"waf":   boolAttr("Enable the WAF (policy agent) log source.", false),
			"mcp":   boolAttr("Enable the MCP Gateway events source.", false),
		},
	}
}

func (r *VectorSourcesResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.cli = getClient(req, resp)
}

func (r *VectorSourcesResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan vectorSourcesModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.check(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID = types.Int64Value(vectorSourcesID)
	resp.Diagnostics.Append(setState(ctx, &resp.State, &plan)...)
}

// Read keeps the configured values: reporting the derived sources here would
// show a permanent diff that no apply of this resource could resolve.
func (r *VectorSourcesResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state vectorSourcesModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.ID = types.Int64Value(vectorSourcesID)
	resp.Diagnostics.Append(setState(ctx, &resp.State, &state)...)
}

func (r *VectorSourcesResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan vectorSourcesModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.check(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID = types.Int64Value(vectorSourcesID)
	resp.Diagnostics.Append(setState(ctx, &resp.State, &plan)...)
}

// Delete only removes the resource from state; sources follow the sinks.
func (r *VectorSourcesResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
}

func (r *VectorSourcesResource) ImportState(ctx context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	p, err := r.cli.GetVectorPipeline(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read vector pipeline", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.Int64Value(vectorSourcesID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("corex"), types.BoolValue(p.Sources["corex"]))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("waf"), types.BoolValue(p.Sources["waf"]))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("mcp"), types.BoolValue(p.Sources["mcp"]))...)
}

// check compares the configured sources with the ones coreX derives from its
// enabled sinks and returns a warning for each mismatch.
func (r *VectorSourcesResource) check(ctx context.Context, m *vectorSourcesModel) diag.Diagnostics {
	var diags diag.Diagnostics
	p, err := r.cli.GetVectorPipeline(ctx)
	if err != nil {
		diags.AddError("Failed to read vector pipeline", err.Error())
		return diags
	}
	return vectorSourceMismatches(m, p.Sources)
}

func vectorSourceMismatches(m *vectorSourcesModel, actual map[string]bool) diag.Diagnostics {
	var diags diag.Diagnostics
	wanted := []struct {
		name string
		val  types.Bool
	}{{"corex", m.Corex}, {"waf", m.Waf}, {"mcp", m.Mcp}}
	for _, w := range wanted {
		if w.val.IsNull() || w.val.IsUnknown() || w.val.ValueBool() == actual[w.name] {
			continue
		}
		if w.val.ValueBool() {
			diags.AddAttributeWarning(path.Root(w.name), "Vector source has no enabled sink",
				fmt.Sprintf("The %q source is set to true, but no enabled corex_vector_sink uses it, so coreX keeps it off. "+
					"Add or enable a sink with source = %q.", w.name, w.name))
		} else {
			diags.AddAttributeWarning(path.Root(w.name), "Vector source is on because a sink uses it",
				fmt.Sprintf("The %q source is set to false, but an enabled corex_vector_sink uses it, so coreX keeps it on. "+
					"Disable or remove the sinks with source = %q to turn it off.", w.name, w.name))
		}
	}
	return diags
}
