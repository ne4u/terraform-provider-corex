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
var _ resource.Resource = &NetworkListResource{}
var _ resource.ResourceWithImportState = &NetworkListResource{}

// NetworkListResource defines the corex_network_list resource.
type NetworkListResource struct {
	cli *client.Client
}

func NewNetworkListResource() resource.Resource {
	return &NetworkListResource{}
}

// securityListEntryModel maps an inline entry within a security list.
type securityListEntryModel struct {
	ID    types.Int64  `tfsdk:"id"`
	Value types.String `tfsdk:"value"`
	Note  types.String `tfsdk:"note"`
}

// networkListModel maps the Terraform schema to the API model.
type networkListModel struct {
	ID          types.Int64             `tfsdk:"id"`
	Name        types.String            `tfsdk:"name"`
	Description types.String            `tfsdk:"description"`
	Entries     []securityListEntryModel `tfsdk:"entries"`
}

func (r *NetworkListResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_list"
}

func (r *NetworkListResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a network security list in coreX Manager. Entries can be managed inline or via separate corex_network_list_entry resources.",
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
						"value": stringAttr("Entry value (e.g. CIDR or IP).", true),
						"note":  stringAttr("Optional note.", false),
					}),
				},
			},
		},
	}
}

func (r *NetworkListResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.cli = getClient(req, resp)
}

func (r *NetworkListResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan networkListModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	body := plan.toAPI()
	result, err := r.cli.CreateSecurityList(ctx, "network", requestBody(&plan, body))
	if err != nil {
		resp.Diagnostics.AddError("Failed to create network list", err.Error())
		if result == nil {
			return
		}
	}

	plan.fromAPI(result)
	diags = setState(ctx, &resp.State, &plan)
	resp.Diagnostics.Append(diags...)
}

func (r *NetworkListResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if applyPending(ctx, req, resp) {
		return
	}
	var state networkListModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	l, err := r.cli.GetSecurityList(ctx, "network", int(state.ID.ValueInt64()))
	if err != nil {
		if notFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read network list", err.Error())
		return
	}

	state.fromAPI(l)
	diags = setState(ctx, &resp.State, &state)
	resp.Diagnostics.Append(diags...)
}

func (r *NetworkListResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan networkListModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	body := plan.toAPI()
	result, err := r.cli.UpdateSecurityList(ctx, "network", int(plan.ID.ValueInt64()), requestBody(&plan, body))
	if err != nil {
		resp.Diagnostics.AddError("Failed to update network list", err.Error())
		if result == nil || keepPriorOnApplyError(ctx, err, req, resp) {
			return
		}
	}
	clearApplyPending(ctx, resp)

	plan.fromAPI(result)
	diags = setState(ctx, &resp.State, &plan)
	resp.Diagnostics.Append(diags...)
}

func (r *NetworkListResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state networkListModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.cli.DeleteSecurityList(ctx, "network", int(state.ID.ValueInt64()))
	if err != nil && !notFound(err) {
		resp.Diagnostics.AddError("Failed to delete network list", err.Error())
		return
	}
}

func (r *NetworkListResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Try to import by name: list all network lists, find matching name.
	lists, err := r.cli.ListSecurityLists(ctx, "network")
	if err != nil {
		resp.Diagnostics.AddError("Failed to list network lists for import", err.Error())
		return
	}

	for _, l := range lists {
		if l.Name == req.ID {
			resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.Int64Value(int64(l.ID)))...)
			return
		}
	}

	// Try numeric ID.
	id, err := strconv.Atoi(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Network list not found", fmt.Sprintf("No network list with name or ID %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.Int64Value(int64(id)))...)
}

// toAPI converts the Terraform model to the API model.
func (m *networkListModel) toAPI() *client.SecurityList {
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
func (m *networkListModel) fromAPI(l *client.SecurityList) {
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
