package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ne4u/terraform-provider-corex/internal/client"
)

var _ resource.Resource = &VectorSinkResource{}
var _ resource.ResourceWithImportState = &VectorSinkResource{}

// API defaults applied when source/enabled are omitted. State keeps them null
// when the configuration leaves them unset, so plans stay clean.
const (
	vectorSinkDefaultSource  = "corex"
	vectorSinkDefaultEnabled = true
)

// VectorSinkResource defines the corex_vector_sink resource.
type VectorSinkResource struct {
	cli *client.Client
}

func NewVectorSinkResource() resource.Resource {
	return &VectorSinkResource{}
}

type vectorSinkModel struct {
	ID      types.Int64  `tfsdk:"id"`
	Name    types.String `tfsdk:"name"`
	Type    types.String `tfsdk:"type"`
	Source  types.String `tfsdk:"source"`
	Options types.Map    `tfsdk:"options"`
	Secrets types.Map    `tfsdk:"secrets"`
	Enabled types.Bool   `tfsdk:"enabled"`
}

func (r *VectorSinkResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vector_sink"
}

func (r *VectorSinkResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Vector log sink in coreX Manager.",
		Attributes: map[string]schema.Attribute{
			"id":      idAttr(),
			"name":    stringAttr("Sink name.", true),
			"type":    stringAttr("Vector sink type (aws_s3, azure_logs_ingestion, datadog_logs, elasticsearch, http, new_relic, splunk_hec_logs).", true),
			// These keep their own null handling (see toAPI/fromAPI): the
			// sink is replaced as a whole and secrets are merged into options,
			// so they are not Optional+Computed like most attributes.
			"source":  stringAttrDefaulted("Log source feeding this sink (corex, waf, or mcp)."),
			"options": schema.MapAttribute{ElementType: types.StringType, Optional: true, Description: "Non-secret sink options (bucket, region, endpoints, index, etc.)."},
			"secrets": schema.MapAttribute{ElementType: types.StringType, Optional: true, Sensitive: true, Description: "Secret sink options (API keys, passwords, tokens)."},
			"enabled": boolAttrDefaulted("Whether this sink is enabled."),
		},
	}
}

func (r *VectorSinkResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.cli = getClient(req, resp)
}

func (r *VectorSinkResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan vectorSinkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	body, err := plan.toAPI(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Invalid vector sink options", err.Error())
		return
	}
	result, err := r.cli.CreateVectorSink(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create vector sink", err.Error())
		if result == nil {
			return
		}
	}

	plan.fromAPI(ctx, result, false)
	resp.Diagnostics.Append(setState(ctx, &resp.State, &plan)...)
}

func (r *VectorSinkResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if applyPending(ctx, req, resp) {
		return
	}
	var state vectorSinkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	sink, err := r.cli.GetVectorSink(ctx, int(state.ID.ValueInt64()))
	if err != nil {
		if notFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read vector sink", err.Error())
		return
	}

	state.fromAPI(ctx, sink, true)
	resp.Diagnostics.Append(setState(ctx, &resp.State, &state)...)
}

func (r *VectorSinkResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state vectorSinkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	body, err := plan.toAPI(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Invalid vector sink options", err.Error())
		return
	}
	result, err := r.cli.UpdateVectorSink(ctx, int(state.ID.ValueInt64()), body)
	if err != nil {
		resp.Diagnostics.AddError("Failed to update vector sink", err.Error())
		if result == nil || keepPriorOnApplyError(ctx, err, req, resp) {
			return
		}
	}
	clearApplyPending(ctx, resp)

	plan.ID = state.ID
	plan.fromAPI(ctx, result, false)
	resp.Diagnostics.Append(setState(ctx, &resp.State, &plan)...)
}

func (r *VectorSinkResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state vectorSinkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.cli.DeleteVectorSink(ctx, int(state.ID.ValueInt64())); err != nil && !notFound(err) {
		resp.Diagnostics.AddError("Failed to delete vector sink", err.Error())
	}
}

// ImportState accepts a sink name or numeric ID. Secret options cannot be
// read back, so set `secrets` in configuration after importing.
func (r *VectorSinkResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	sinks, err := r.cli.ListVectorSinks(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to list vector sinks for import", err.Error())
		return
	}
	id, ok := vectorSinkImportID(sinks, req.ID)
	if !ok {
		resp.Diagnostics.AddError("Vector sink not found", fmt.Sprintf("No vector sink with ID or name %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.Int64Value(int64(id)))...)
}

// vectorSinkImportID resolves an import ID the same way as
// corex_mcp_team_member: a numeric ID that exists wins, then a name.
func vectorSinkImportID(sinks []client.VectorSink, importID string) (int, bool) {
	if id, err := strconv.Atoi(importID); err == nil {
		for _, s := range sinks {
			if s.ID == id {
				return id, true
			}
		}
	}
	for _, s := range sinks {
		if s.Name == importID {
			return s.ID, true
		}
	}
	return 0, false
}

// toAPI builds the request body. Secrets are merged into options, which is
// where the API expects them; it encrypts them at rest.
func (m *vectorSinkModel) toAPI(ctx context.Context) (*client.VectorSink, error) {
	opts := map[string]interface{}{}
	for k, v := range stringMapToGo(ctx, m.Options) {
		opts[k] = optionToAPI(v)
	}
	for k, v := range stringMapToGo(ctx, m.Secrets) {
		if _, dup := opts[k]; dup {
			return nil, fmt.Errorf("option %q is set in both options and secrets", k)
		}
		opts[k] = v
	}

	s := &client.VectorSink{
		Name:    m.Name.ValueString(),
		Type:    m.Type.ValueString(),
		Source:  vectorSinkDefaultSource,
		Options: opts,
		Enabled: vectorSinkDefaultEnabled,
	}
	if !m.Source.IsNull() && !m.Source.IsUnknown() {
		s.Source = m.Source.ValueString()
	}
	if !m.Enabled.IsNull() && !m.Enabled.IsUnknown() {
		s.Enabled = m.Enabled.ValueBool()
	}
	return s, nil
}

// fromAPI refreshes the model from the API response. `secrets` is write-only
// and kept as configured. Masked secret values are never written to
// `options`; a secret configured under `options` keeps its configured value.
//
// After Create/Update (refreshAll false) only configured option keys are
// kept: `options` is not Computed, so a key the server added would make the
// result differ from the plan. coreX stores options as sent today, but this
// keeps applies working if it ever fills in defaults. Read (refreshAll true)
// shows every key, so keys added outside Terraform appear as drift.
func (m *vectorSinkModel) fromAPI(ctx context.Context, s *client.VectorSink, refreshAll bool) {
	m.ID = types.Int64Value(int64(s.ID))
	m.Name = types.StringValue(s.Name)
	m.Type = types.StringValue(s.Type)

	if !m.Source.IsNull() || s.Source != vectorSinkDefaultSource {
		m.Source = types.StringValue(s.Source)
	}
	if !m.Enabled.IsNull() || s.Enabled != vectorSinkDefaultEnabled {
		m.Enabled = types.BoolValue(s.Enabled)
	}

	prior := stringMapToGo(ctx, m.Options)
	secretKeys := stringMapToGo(ctx, m.Secrets)
	opts := map[string]string{}
	for k, v := range s.Options {
		if v == nil {
			continue
		}
		if _, isSecret := secretKeys[k]; isSecret {
			continue
		}
		p, hadPrior := prior[k]
		if !hadPrior && !refreshAll {
			continue
		}
		if str, ok := v.(string); ok && str == client.VectorSecretMask {
			if hadPrior {
				opts[k] = p
			}
			continue
		}
		if hadPrior && sameOptionValue(p, v) {
			opts[k] = p
			continue
		}
		opts[k] = optionFromAPI(v)
	}
	if m.Options.IsNull() && len(opts) == 0 {
		return
	}
	m.Options = goMapToString(ctx, opts)
}

// optionToAPI sends a JSON object string (e.g. http `headers`) as an object,
// which is how the API stores structured options. Everything else is sent as
// a string; the API accepts comma-separated strings for list options.
func optionToAPI(v string) interface{} {
	t := strings.TrimSpace(v)
	if strings.HasPrefix(t, "{") {
		var obj map[string]interface{}
		if json.Unmarshal([]byte(t), &obj) == nil {
			return obj
		}
	}
	return v
}

// optionFromAPI renders an API option value as a string: lists comma-joined,
// objects as JSON (matching the coreX Terraform export).
func optionFromAPI(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case []interface{}:
		parts := make([]string, len(t))
		for i, e := range t {
			parts[i] = optionFromAPI(e)
		}
		return strings.Join(parts, ",")
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprint(t)
		}
		return string(b)
	}
}

// sameOptionValue reports whether a configured string and an API value mean
// the same thing, so formatting differences don't show as drift.
func sameOptionValue(configured string, api interface{}) bool {
	switch t := api.(type) {
	case string:
		return configured == t
	case []interface{}:
		parts := strings.Split(configured, ",")
		if len(parts) != len(t) {
			return false
		}
		for i, e := range t {
			if strings.TrimSpace(parts[i]) != optionFromAPI(e) {
				return false
			}
		}
		return true
	case map[string]interface{}:
		var obj map[string]interface{}
		return json.Unmarshal([]byte(configured), &obj) == nil && reflect.DeepEqual(obj, t)
	default:
		return configured == optionFromAPI(api)
	}
}
