package resources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ne4u/terraform-provider-corex/internal/client"
)

const globalOptionsID = "global-opts"

var _ resource.Resource = &GlobalOptionsResource{}

// GlobalOptionsResource defines the corex_global_options resource (singleton).
// The resource models the full list of global HAProxy options.
type GlobalOptionsResource struct {
	cli *client.Client
}

func NewGlobalOptionsResource() resource.Resource {
	return &GlobalOptionsResource{}
}

type haproxyOptionModel struct {
	Target    types.String `tfsdk:"target"`
	Directive types.String `tfsdk:"directive"`
	Value     types.String `tfsdk:"value"`
	Enabled   types.Bool   `tfsdk:"enabled"`
}

type globalOptionsModel struct {
	ID      types.String         `tfsdk:"id"`
	Options []haproxyOptionModel `tfsdk:"options"`
}

func (r *GlobalOptionsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_global_options"
}

func (r *GlobalOptionsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages the global HAProxy options list in coreX Manager (singleton).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Fixed singleton identifier.",
				Computed:    true,
				PlanModifiers: keepStringState,
			},
			"options": schema.ListNestedAttribute{
				Description: "Global HAProxy options.",
				Required:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: haproxyOptionAttrs(),
				},
			},
		},
	}
}

func (r *GlobalOptionsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.cli = getClient(req, resp)
}

func (r *GlobalOptionsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan globalOptionsModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	opts := plan.toAPI()
	result, err := r.cli.UpdateGlobalOptions(ctx, requestItems(plan.Options, opts))
	if err != nil {
		resp.Diagnostics.AddError("Failed to set global options", err.Error())
		if result == nil {
			return
		}
	}

	plan.fromAPI(result)
	plan.ID = types.StringValue(globalOptionsID)
	diags = setState(ctx, &resp.State, &plan)
	resp.Diagnostics.Append(diags...)
}

func (r *GlobalOptionsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if applyPending(ctx, req, resp) {
		return
	}
	var state globalOptionsModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	opts, err := r.cli.GetGlobalOptions(ctx)
	if err != nil {
		if notFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read global options", err.Error())
		return
	}

	state.fromAPI(opts)
	state.ID = types.StringValue(globalOptionsID)
	diags = setState(ctx, &resp.State, &state)
	resp.Diagnostics.Append(diags...)
}

func (r *GlobalOptionsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan globalOptionsModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	opts := plan.toAPI()
	result, err := r.cli.UpdateGlobalOptions(ctx, requestItems(plan.Options, opts))
	if err != nil {
		resp.Diagnostics.AddError("Failed to update global options", err.Error())
		if result == nil || keepPriorOnApplyError(ctx, err, req, resp) {
			return
		}
	}
	clearApplyPending(ctx, resp)

	plan.fromAPI(result)
	plan.ID = types.StringValue(globalOptionsID)
	diags = setState(ctx, &resp.State, &plan)
	resp.Diagnostics.Append(diags...)
}

func (r *GlobalOptionsResource) Delete(ctx context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// Singleton: delete is a no-op.
	_ = ctx
}

func (r *GlobalOptionsResource) ImportState(ctx context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Singleton: any import ID is accepted; the fixed identifier is set on Read.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.StringValue(globalOptionsID))...)
}

func (m *globalOptionsModel) toAPI() []client.HaproxyOption {
	return haproxyOptionsToAPI(m.Options)
}

// haproxyOptionAttrs is the nested schema for a raw HAProxy option, shared
// by corex_global_options and corex_backend. Unset target/enabled take the
// server defaults ("section", true).
func haproxyOptionAttrs() map[string]schema.Attribute {
	return nestedAttrs(map[string]schema.Attribute{
		"target":    stringAttr("Option target: section (default) or bind.", false),
		"directive": stringAttr("HAProxy directive.", true),
		"value":     stringAttr("Directive value.", true),
		"enabled":   boolAttr("Whether this option is enabled (default true).", false),
	})
}

func haproxyOptionsToAPI(models []haproxyOptionModel) []client.HaproxyOption {
	opts := make([]client.HaproxyOption, 0, len(models))
	for _, o := range models {
		opts = append(opts, client.HaproxyOption{
			Target:    o.Target.ValueString(),
			Directive: o.Directive.ValueString(),
			Value:     o.Value.ValueString(),
			Enabled:   o.Enabled.ValueBool(),
		})
	}
	return opts
}

func haproxyOptionsFromAPI(opts []client.HaproxyOption) []haproxyOptionModel {
	out := make([]haproxyOptionModel, 0, len(opts))
	for _, o := range opts {
		out = append(out, haproxyOptionModel{
			Target:    types.StringValue(o.Target),
			Directive: types.StringValue(o.Directive),
			Value:     types.StringValue(o.Value),
			Enabled:   types.BoolValue(o.Enabled),
		})
	}
	return out
}

func (m *globalOptionsModel) fromAPI(opts []client.HaproxyOption) {
	m.Options = haproxyOptionsFromAPI(opts)
}
