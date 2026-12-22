package resources

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ne4u/terraform-provider-corex/internal/client"
)

// Ensure the implementation satisfies the resource.Resource interface.
var _ resource.Resource = &PatternListResource{}
var _ resource.ResourceWithImportState = &PatternListResource{}

// PatternListResource defines the corex_pattern_list resource.
type PatternListResource struct {
	cli *client.Client
}

func NewPatternListResource() resource.Resource {
	return &PatternListResource{}
}

// patternListModel maps the Terraform schema to the API model.
type patternListModel struct {
	ID          types.Int64  `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String            `tfsdk:"description"`
	Entries     []securityListEntryModel `tfsdk:"entries"`
}

func (r *PatternListResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_pattern_list"
}

func (r *PatternListResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a pattern security list in coreX Manager.",
		Attributes: map[string]schema.Attribute{
			"id":          idAttr(),
			"name":        stringAttr("List name.", true),
			"description": stringAttr("Optional description.", false),
			"entries": schema.ListNestedAttribute{
				Description: "Inline entries for this list. When set, replaces all existing entries (an empty list removes them all). When omitted, entries are not managed by this resource.",
				Optional:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: nestedAttrs(map[string]schema.Attribute{
						"id":    idAttr(),
						"value": stringAttr("Entry value.", true),
						"note":  stringAttr("Optional note.", false),
					}),
				},
			},
		},
	}
}

func (r *PatternListResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.cli = getClient(req, resp)
}

func (r *PatternListResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan patternListModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	body := plan.toAPI()
	result, err := r.cli.CreateSecurityList(ctx, "pattern", requestBody(&plan, body))
	if err != nil {
		resp.Diagnostics.AddError("Failed to create pattern list", err.Error())
		if result == nil {
			return
		}
	}

	plan.fromAPI(result)
	diags = setState(ctx, &resp.State, &plan)
	resp.Diagnostics.Append(diags...)
}

func (r *PatternListResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if applyPending(ctx, req, resp) {
		return
	}
	var state patternListModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	l, err := r.cli.GetSecurityList(ctx, "pattern", int(state.ID.ValueInt64()))
	if err != nil {
		if notFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read pattern list", err.Error())
		return
	}

	state.fromAPI(l)
	diags = setState(ctx, &resp.State, &state)
	resp.Diagnostics.Append(diags...)
}

func (r *PatternListResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan patternListModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	body := plan.toAPI()
	result, err := r.cli.UpdateSecurityList(ctx, "pattern", int(plan.ID.ValueInt64()), requestBody(&plan, body))
	if err != nil {
		resp.Diagnostics.AddError("Failed to update pattern list", err.Error())
		if result == nil || keepPriorOnApplyError(ctx, err, req, resp) {
			return
		}
	}
	clearApplyPending(ctx, resp)

	plan.fromAPI(result)
	diags = setState(ctx, &resp.State, &plan)
	resp.Diagnostics.Append(diags...)
}

func (r *PatternListResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state patternListModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.cli.DeleteSecurityList(ctx, "pattern", int(state.ID.ValueInt64()))
	if err != nil && !notFound(err) {
		resp.Diagnostics.AddError("Failed to delete pattern list", err.Error())
		return
	}
}

func (r *PatternListResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	lists, err := r.cli.ListSecurityLists(ctx, "pattern")
	if err != nil {
		resp.Diagnostics.AddError("Failed to list pattern lists for import", err.Error())
		return
	}

	for _, l := range lists {
		if l.Name == req.ID {
			resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.Int64Value(int64(l.ID)))...)
			return
		}
	}

	id, err := strconv.Atoi(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Pattern list not found", fmt.Sprintf("No pattern list with name or ID %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.Int64Value(int64(id)))...)
}

// toAPI converts the Terraform model to the API model.
func (m *patternListModel) toAPI() *client.SecurityList {
	l := &client.SecurityList{
		Name: m.Name.ValueString(),
	}
	if !m.Description.IsNull() {
		l.Description = stringPtr(m.Description.ValueString())
	}
	if m.Entries != nil {
		entries := make([]client.SecurityListEntry, 0, len(m.Entries))
		for _, e := range m.Entries {
			entry := client.SecurityListEntry{Value: e.Value.ValueString()}
			if !e.Note.IsNull() {
				entry.Note = stringPtr(e.Note.ValueString())
			}
			entries = append(entries, entry)
		}
		l.Entries = entries
	}
	return l
}

// fromAPI populates the Terraform model from the API model.
func (m *patternListModel) fromAPI(l *client.SecurityList) {
	m.ID = types.Int64Value(int64(l.ID))
	m.Name = types.StringValue(l.Name)
	if l.Description != nil {
		m.Description = types.StringValue(*l.Description)
	} else {
		m.Description = types.StringNull()
	}
	// Entries are only tracked when configured here; they may be managed
	// by separate list entry resources instead.
	if m.Entries != nil {
		entries := make([]securityListEntryModel, 0, len(l.Entries))
		for _, e := range l.Entries {
			em := securityListEntryModel{
				ID:    types.Int64Value(int64(e.ID)),
				Value: types.StringValue(e.Value),
			}
			if e.Note != nil {
				em.Note = types.StringValue(*e.Note)
			}
			entries = append(entries, em)
		}
		m.Entries = entries
	}
}
