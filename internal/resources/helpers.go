package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ne4u/terraform-provider-corex/internal/client"
)

// getClient extracts the client from the resource Configure response.
func getClient(req resource.ConfigureRequest, resp *resource.ConfigureResponse) *client.Client {
	if req.ProviderData == nil {
		return nil
	}
	cli, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Provider Data Type",
			fmt.Sprintf("Expected *client.Client, got: %T", req.ProviderData),
		)
		return nil
	}
	return cli
}

// Optional attributes are Optional+Computed: when the configuration leaves
// one out, the server's value is used and stored, rather than Terraform
// expecting null. UseStateForUnknown keeps the stored value during updates,
// so unrelated changes don't show every such attribute as "known after
// apply". Attributes that must reset to a server default when removed from
// configuration use the *Defaulted helpers with optional_defaults.go instead.

// intAttr creates a schema.Int64Attribute with optional description.
func intAttr(desc string, req bool) schema.Int64Attribute {
	a := schema.Int64Attribute{Description: desc}
	if req {
		a.Required = true
	} else {
		a.Optional = true
		a.Computed = true
		a.PlanModifiers = []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}
	}
	return a
}

// intAttrDefaulted is an optional, non-computed Int64 attribute whose unset
// value is sent as the API default (see optional_defaults.go).
func intAttrDefaulted(desc string) schema.Int64Attribute {
	return schema.Int64Attribute{Description: desc, Optional: true}
}

// intAttrComputed creates a schema.Int64Attribute that is computed (read-only).
func intAttrComputed(desc string) schema.Int64Attribute {
	return schema.Int64Attribute{
		Description: desc,
		Computed:    true,
	}
}

// stringAttr creates a schema.StringAttribute with optional description.
func stringAttr(desc string, req bool) schema.StringAttribute {
	a := schema.StringAttribute{Description: desc}
	if req {
		a.Required = true
	} else {
		a.Optional = true
		a.Computed = true
		a.PlanModifiers = []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	}
	return a
}

// stringAttrDefaulted is an optional, non-computed String attribute whose
// unset value is sent as the API default (see optional_defaults.go).
func stringAttrDefaulted(desc string) schema.StringAttribute {
	return schema.StringAttribute{Description: desc, Optional: true}
}

// stringAttrComputed creates a schema.StringAttribute that is computed (read-only).
func stringAttrComputed(desc string) schema.StringAttribute {
	return schema.StringAttribute{
		Description: desc,
		Computed:    true,
	}
}

// stringAttrSensitive creates a sensitive schema.StringAttribute.
func stringAttrSensitive(desc string, req bool) schema.StringAttribute {
	a := stringAttr(desc, req)
	a.Sensitive = true
	return a
}

// stringAttrSensitiveComputed creates a sensitive, computed schema.StringAttribute.
func stringAttrSensitiveComputed(desc string) schema.StringAttribute {
	return schema.StringAttribute{
		Description: desc,
		Sensitive:   true,
		Computed:    true,
	}
}

// boolAttr creates a schema.BoolAttribute with optional description.
func boolAttr(desc string, req bool) schema.BoolAttribute {
	a := schema.BoolAttribute{Description: desc}
	if req {
		a.Required = true
	} else {
		a.Optional = true
		a.Computed = true
		a.PlanModifiers = []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}
	}
	return a
}

// boolAttrDefaulted is an optional, non-computed Bool attribute whose unset
// value is sent as the API default (see optional_defaults.go).
func boolAttrDefaulted(desc string) schema.BoolAttribute {
	return schema.BoolAttribute{Description: desc, Optional: true}
}

// boolAttrComputed creates a schema.BoolAttribute that is computed (read-only).
func boolAttrComputed(desc string) schema.BoolAttribute {
	return schema.BoolAttribute{
		Description: desc,
		Computed:    true,
	}
}

func optionalList(desc string, elem attr.Type, req bool) schema.ListAttribute {
	a := schema.ListAttribute{ElementType: elem, Description: desc}
	if req {
		a.Required = true
	} else {
		a.Optional = true
		a.Computed = true
		a.PlanModifiers = []planmodifier.List{listplanmodifier.UseStateForUnknown()}
	}
	return a
}

func optionalMap(desc string, elem attr.Type, req bool) schema.MapAttribute {
	a := schema.MapAttribute{ElementType: elem, Description: desc}
	if req {
		a.Required = true
	} else {
		a.Optional = true
		a.Computed = true
		a.PlanModifiers = []planmodifier.Map{mapplanmodifier.UseStateForUnknown()}
	}
	return a
}

// listAttr creates a schema.ListAttribute of strings.
func listAttr(desc string, req bool) schema.ListAttribute {
	return optionalList(desc, types.StringType, req)
}

// listIntAttr creates a schema.ListAttribute of int64s.
func listIntAttr(desc string, req bool) schema.ListAttribute {
	return optionalList(desc, types.Int64Type, req)
}

// mapAttr creates a schema.MapAttribute of strings.
func mapAttr(desc string, req bool) schema.MapAttribute {
	return optionalMap(desc, types.StringType, req)
}

// keepStringState keeps a computed string's stored value during updates;
// used for IDs and other values that never change once assigned.
var keepStringState = []planmodifier.String{stringplanmodifier.UseStateForUnknown()}

// keepListState keeps a computed list's stored value during updates.
var keepListState = []planmodifier.List{listplanmodifier.UseStateForUnknown()}

// keepComputed keeps a computed string's stored value during updates.
func keepComputed(a schema.StringAttribute) schema.StringAttribute {
	a.PlanModifiers = keepStringState
	return a
}

// idAttr returns the standard id attribute (computed, used as state key).
// The ID never changes, so the planned value is taken from state; without
// this it is unknown during updates and the update would target ID 0.
func idAttr() schema.Int64Attribute {
	return schema.Int64Attribute{
		Description:   "Numeric ID assigned by coreX.",
		Computed:      true,
		PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
	}
}

// nestedAttrs removes plan modifiers from attributes used inside a nested
// list/object. UseStateForUnknown matches prior state by list index, so after
// a reorder it would plan another element's values; inside nested objects,
// unset attributes are left unknown and filled in from the API instead.
func nestedAttrs(attrs map[string]schema.Attribute) map[string]schema.Attribute {
	for k, a := range attrs {
		switch t := a.(type) {
		case schema.StringAttribute:
			t.PlanModifiers = nil
			attrs[k] = t
		case schema.Int64Attribute:
			t.PlanModifiers = nil
			attrs[k] = t
		case schema.BoolAttribute:
			t.PlanModifiers = nil
			attrs[k] = t
		case schema.ListAttribute:
			t.PlanModifiers = nil
			attrs[k] = t
		case schema.MapAttribute:
			t.PlanModifiers = nil
			attrs[k] = t
		}
	}
	return attrs
}

// parseID parses a string state ID into an int.
func parseID(id string) (int, error) {
	n, err := strconv.Atoi(id)
	if err != nil {
		return 0, fmt.Errorf("failed to parse ID %q: %w", id, err)
	}
	return n, nil
}

// stringListToSlice converts a types.List of strings to a Go []string.
func stringListToSlice(ctx context.Context, l types.List) []string {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	result := make([]string, 0, len(l.Elements()))
	for _, v := range l.Elements() {
		if s, ok := v.(types.String); ok {
			result = append(result, s.ValueString())
		}
	}
	return result
}

// sliceToStringList converts a Go []string to a types.List.
func sliceToStringList(ctx context.Context, s []string) types.List {
	if s == nil {
		return types.ListNull(types.StringType)
	}
	elems := make([]attr.Value, 0, len(s))
	for _, v := range s {
		elems = append(elems, types.StringValue(v))
	}
	l, diags := types.ListValue(types.StringType, elems)
	_ = diags
	return l
}

// intListToSlice converts a types.List of int64s to a Go []int.
func intListToSlice(ctx context.Context, l types.List) []int {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	result := make([]int, 0, len(l.Elements()))
	for _, v := range l.Elements() {
		if i, ok := v.(types.Int64); ok {
			result = append(result, int(i.ValueInt64()))
		}
	}
	return result
}

// sliceToIntList converts a Go []int to a types.List.
func sliceToIntList(ctx context.Context, s []int) types.List {
	if s == nil {
		return types.ListNull(types.Int64Type)
	}
	elems := make([]attr.Value, 0, len(s))
	for _, v := range s {
		elems = append(elems, types.Int64Value(int64(v)))
	}
	l, diags := types.ListValue(types.Int64Type, elems)
	_ = diags
	return l
}

// stringMapToGo converts a types.Map of strings to a Go map[string]string.
func stringMapToGo(ctx context.Context, m types.Map) map[string]string {
	if m.IsNull() || m.IsUnknown() {
		return nil
	}
	result := make(map[string]string)
	for k, v := range m.Elements() {
		if s, ok := v.(types.String); ok {
			result[k] = s.ValueString()
		}
	}
	return result
}

// goMapToString converts a Go map[string]string to a types.Map.
func goMapToString(ctx context.Context, m map[string]string) types.Map {
	if m == nil {
		return types.MapNull(types.StringType)
	}
	elems := make(map[string]attr.Value, len(m))
	for k, v := range m {
		elems[k] = types.StringValue(v)
	}
	mp, diags := types.MapValue(types.StringType, elems)
	_ = diags
	return mp
}

// ptr returns a pointer to the given value.
func ptr[T any](v T) *T {
	return &v
}

// ptrVal returns the value pointed to, or the zero value if nil.
func ptrVal[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// intPtr returns a pointer to the given int.
func intPtr(v int) *int { return &v }

// stringPtr returns a pointer to the given string.
func stringPtr(v string) *string { return &v }

// boolPtr returns a pointer to the given bool.
func boolPtr(v bool) *bool { return &v }

// intFromPtr returns the value or nil from a *int.
func intFromPtr(p *int) interface{} {
	if p == nil {
		return nil
	}
	return *p
}

// stringFromPtr returns the value or nil from a *string.
func stringFromPtr(p *string) interface{} {
	if p == nil {
		return nil
	}
	return *p
}

// nilIfEmpty returns nil if the string is empty, otherwise the string.
func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// zeroIfNil returns 0 if p is nil, otherwise *p.
func zeroIfNil(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// emptyIfNil returns "" if p is nil, otherwise *p.
func emptyIfNil(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// stringMapToGoInterface converts a types.Map of strings to a Go
// map[string]interface{} (values kept as strings).
func stringMapToGoInterface(ctx context.Context, m types.Map) map[string]interface{} {
	if m.IsNull() || m.IsUnknown() {
		return nil
	}
	result := make(map[string]interface{})
	for k, v := range m.Elements() {
		if s, ok := v.(types.String); ok {
			result[k] = s.ValueString()
		}
	}
	return result
}

// interfaceMapToString converts a Go map[string]interface{} to a types.Map of
// strings (values stringified via fmt.Sprint).
func interfaceMapToString(ctx context.Context, m map[string]interface{}) types.Map {
	if m == nil {
		return types.MapNull(types.StringType)
	}
	elems := make(map[string]attr.Value, len(m))
	for k, v := range m {
		elems[k] = types.StringValue(fmt.Sprint(v))
	}
	mp, diags := types.MapValue(types.StringType, elems)
	_ = diags
	return mp
}

// stringListMapToGo converts a types.Map of types.List (of strings) to a Go
// map[string][]string.
func stringListMapToGo(ctx context.Context, m types.Map) map[string][]string {
	if m.IsNull() || m.IsUnknown() {
		return nil
	}
	result := make(map[string][]string)
	for k, v := range m.Elements() {
		l, ok := v.(types.List)
		if !ok {
			continue
		}
		result[k] = stringListToSlice(ctx, l)
	}
	return result
}

// goMapToStringListMap converts a Go map[string][]string to a types.Map of
// types.List (of strings).
func goMapToStringListMap(ctx context.Context, m map[string][]string) types.Map {
	elemType := types.ListType{ElemType: types.StringType}
	if m == nil {
		return types.MapNull(elemType)
	}
	elems := make(map[string]attr.Value, len(m))
	for k, vals := range m {
		if vals == nil {
			vals = []string{}
		}
		elems[k] = sliceToStringList(ctx, vals)
	}
	mp, diags := types.MapValue(elemType, elems)
	_ = diags
	return mp
}

// notFound reports whether err is an API 404.
func notFound(err error) bool {
	return client.IsNotFound(err)
}

// mapIntAttr creates a schema.MapAttribute of int64s.
func mapIntAttr(desc string, req bool) schema.MapAttribute {
	return optionalMap(desc, types.Int64Type, req)
}

// mapAttrSensitive creates a sensitive schema.MapAttribute of strings.
func mapAttrSensitive(desc string, req bool) schema.MapAttribute {
	a := optionalMap(desc, types.StringType, req)
	a.Sensitive = true
	return a
}

// listAttrComputed creates a computed schema.ListAttribute of strings.
func listAttrComputed(desc string) schema.ListAttribute {
	return schema.ListAttribute{
		ElementType: types.StringType,
		Description: desc,
		Computed:    true,
	}
}

// mapIntToGo converts a types.Map of int64s to a Go map[string]int.
func mapIntToGo(ctx context.Context, m types.Map) map[string]int {
	if m.IsNull() || m.IsUnknown() {
		return nil
	}
	result := make(map[string]int)
	for k, v := range m.Elements() {
		if i, ok := v.(types.Int64); ok {
			result[k] = int(i.ValueInt64())
		}
	}
	return result
}

// goMapIntToMap converts a Go map[string]int to a types.Map.
func goMapIntToMap(ctx context.Context, m map[string]int) types.Map {
	if m == nil {
		return types.MapNull(types.Int64Type)
	}
	elems := make(map[string]attr.Value, len(m))
	for k, v := range m {
		elems[k] = types.Int64Value(int64(v))
	}
	mp, diags := types.MapValue(types.Int64Type, elems)
	_ = diags
	return mp
}

// jsonFromAPI returns the JSON-string attribute value for an API map. If the
// prior value (plan or state) holds equivalent JSON, it is kept as written, so
// formatting or key order in configuration doesn't cause an inconsistent
// result or a perpetual diff.
func jsonFromAPI(prior types.String, m map[string]interface{}) types.String {
	if !prior.IsNull() && !prior.IsUnknown() {
		var p interface{}
		if json.Unmarshal([]byte(prior.ValueString()), &p) == nil {
			var a interface{}
			if raw, err := json.Marshal(m); err == nil && json.Unmarshal(raw, &a) == nil {
				if pm, ok := p.(map[string]interface{}); ok && len(pm) == 0 && m == nil {
					return prior
				}
				if reflect.DeepEqual(p, a) {
					return prior
				}
			}
		}
	}
	return types.StringValue(goMapToJSON(m))
}

// withReplace adds RequiresReplace after any existing plan modifiers.
func withReplace[T schema.StringAttribute | schema.Int64Attribute](a T) T {
	switch t := any(a).(type) {
	case schema.StringAttribute:
		t.PlanModifiers = append(append([]planmodifier.String{}, t.PlanModifiers...), stringplanmodifier.RequiresReplace())
		return any(t).(T)
	case schema.Int64Attribute:
		t.PlanModifiers = append(append([]planmodifier.Int64{}, t.PlanModifiers...), int64planmodifier.RequiresReplace())
		return any(t).(T)
	}
	return a
}

// jsonMapToGo parses a JSON string into a map[string]interface{}.
func jsonMapToGo(s string) map[string]interface{} {
	if s == "" {
		return nil
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil
	}
	return m
}

// goMapToJSON marshals a map[string]interface{} to a JSON string.
func goMapToJSON(m map[string]interface{}) string {
	if m == nil {
		return ""
	}
	data, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	return string(data)
}
