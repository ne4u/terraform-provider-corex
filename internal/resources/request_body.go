package resources

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// coreX Manager's create endpoints fill in defaults for missing fields, and
// its update endpoints change only the fields present in the body
// (exclude_unset). A field sent as null or as a Go zero value overwrites
// the stored value or fails validation. requestBody therefore builds the JSON
// body from what Terraform actually knows:
//
//   - fields for model attributes whose planned value is unknown or null
//     (optional attributes not set in configuration) are left out, so the
//     server keeps its value or applies its default. Attributes listed in
//     keep are always sent: they use optional_defaults.go, where toAPI sends
//     the API default explicitly so removing them from configuration resets
//     them;
//   - nested lists/objects held as Go slices or pointers are left out when
//     nil (not configured), so lists managed elsewhere are not replaced;
//   - fields the model doesn't have (servers, options, timestamps...) are
//     left out when they are null or zero, so they are never wiped.
//
// The same rules apply inside nested objects.
func requestBody(model interface{}, api interface{}, keep ...string) map[string]interface{} {
	raw, err := json.Marshal(api)
	if err != nil {
		return nil
	}
	var body map[string]interface{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&body); err != nil {
		return nil
	}
	kept := map[string]interface{}{}
	for _, k := range keep {
		if v, ok := body[k]; ok {
			kept[k] = v
		}
	}
	pruneStruct(body, reflect.ValueOf(model))
	// The object's ID travels in the URL; toAPI never sets it in the body.
	delete(body, "id")
	for k, v := range kept {
		body[k] = v
	}
	return body
}

// requestItems is requestBody for a top-level JSON array: models is a slice
// of model structs and api the matching slice of API structs.
func requestItems(models interface{}, api interface{}) []interface{} {
	raw, err := json.Marshal(api)
	if err != nil {
		return nil
	}
	var items []interface{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&items); err != nil || items == nil {
		return []interface{}{}
	}
	mv := reflect.ValueOf(models)
	if mv.Kind() == reflect.Slice && mv.Len() == len(items) {
		for i := range items {
			if m, ok := items[i].(map[string]interface{}); ok {
				pruneStruct(m, mv.Index(i))
			}
		}
	}
	return items
}

// pruneStruct removes keys from body according to the model struct v.
func pruneStruct(body map[string]interface{}, v reflect.Value) {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return
	}
	fields := map[string]reflect.Value{}
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		tag := t.Field(i).Tag.Get("tfsdk")
		if tag == "" || tag == "-" {
			continue
		}
		fields[tag] = v.Field(i)
	}
	for k, jv := range body {
		fv, inModel := fields[k]
		if !inModel {
			if isZeroJSON(jv) {
				delete(body, k)
			}
			continue
		}
		if !pruneField(body, k, jv, fv) {
			delete(body, k)
		}
	}
}

// pruneField prunes the JSON value jv for a model field fv. It returns false
// if the key should be removed entirely.
func pruneField(body map[string]interface{}, k string, jv interface{}, fv reflect.Value) bool {
	if av, ok := fv.Interface().(attr.Value); ok {
		if av.IsUnknown() || av.IsNull() {
			return false
		}
		pruneAttr(jv, av)
		return true
	}
	switch fv.Kind() {
	case reflect.Slice:
		if fv.IsNil() {
			return false
		}
		if arr, ok := jv.([]interface{}); ok && len(arr) == fv.Len() {
			for i := range arr {
				if m, ok := arr[i].(map[string]interface{}); ok {
					pruneStruct(m, fv.Index(i))
				}
			}
		}
	case reflect.Pointer:
		if fv.IsNil() {
			return false
		}
		if m, ok := jv.(map[string]interface{}); ok {
			pruneStruct(m, fv)
		}
	}
	return true
}

// pruneAttr removes unknown nested attributes from a JSON value built from a
// framework list/set/map/object value.
func pruneAttr(jv interface{}, av attr.Value) {
	switch t := av.(type) {
	case types.Object:
		m, ok := jv.(map[string]interface{})
		if !ok {
			return
		}
		for name, inner := range t.Attributes() {
			if inner.IsUnknown() || inner.IsNull() {
				delete(m, name)
			} else if sub, ok := m[name]; ok {
				pruneAttr(sub, inner)
			}
		}
	case types.List:
		pruneElems(jv, t.Elements())
	case types.Set:
		pruneElems(jv, t.Elements())
	case types.Map:
		m, ok := jv.(map[string]interface{})
		if !ok {
			return
		}
		for name, inner := range t.Elements() {
			if sub, ok := m[name]; ok {
				pruneAttr(sub, inner)
			}
		}
	}
}

func pruneElems(jv interface{}, elems []attr.Value) {
	arr, ok := jv.([]interface{})
	if !ok || len(arr) != len(elems) {
		return
	}
	for i := range arr {
		pruneAttr(arr[i], elems[i])
	}
}

// isZeroJSON reports whether a decoded JSON value is null or a Go zero value
// (including an unset time.Time).
func isZeroJSON(v interface{}) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == "" || strings.HasPrefix(t, "0001-01-01T00:00:00")
	case bool:
		return !t
	case json.Number:
		f, err := t.Float64()
		return err == nil && f == 0
	case []interface{}:
		return len(t) == 0
	case map[string]interface{}:
		return len(t) == 0
	}
	return false
}

// setState stores model in state after turning any values that are still
// unknown into null. Optional+Computed attributes are unknown in the plan
// when not configured; if the API response did not fill one in, Terraform
// would reject the unknown value after apply.
func setState(ctx context.Context, state *tfsdk.State, model interface{}) diag.Diagnostics {
	resolveUnknowns(ctx, reflect.ValueOf(model))
	return state.Set(ctx, model)
}

func resolveUnknowns(ctx context.Context, v reflect.Value) {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.Struct:
		if _, ok := v.Interface().(attr.Value); ok {
			return
		}
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if !f.CanSet() {
				continue
			}
			if av, ok := f.Interface().(attr.Value); ok {
				nv := nullUnknown(ctx, av)
				if rv := reflect.ValueOf(nv); rv.Type().AssignableTo(f.Type()) {
					f.Set(rv)
				}
				continue
			}
			resolveUnknowns(ctx, f)
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			resolveUnknowns(ctx, v.Index(i).Addr())
		}
	}
}

// nullUnknown returns v with unknown values (at any depth) replaced by null.
func nullUnknown(ctx context.Context, v attr.Value) attr.Value {
	switch t := v.(type) {
	case types.String:
		if t.IsUnknown() {
			return types.StringNull()
		}
	case types.Bool:
		if t.IsUnknown() {
			return types.BoolNull()
		}
	case types.Int64:
		if t.IsUnknown() {
			return types.Int64Null()
		}
	case types.Float64:
		if t.IsUnknown() {
			return types.Float64Null()
		}
	case types.Number:
		if t.IsUnknown() {
			return types.NumberNull()
		}
	case types.List:
		if t.IsUnknown() {
			return types.ListNull(t.ElementType(ctx))
		}
		if t.IsNull() {
			return t
		}
		elems := make([]attr.Value, 0, len(t.Elements()))
		for _, e := range t.Elements() {
			elems = append(elems, nullUnknown(ctx, e))
		}
		if l, d := types.ListValue(t.ElementType(ctx), elems); !d.HasError() {
			return l
		}
	case types.Set:
		if t.IsUnknown() {
			return types.SetNull(t.ElementType(ctx))
		}
		if t.IsNull() {
			return t
		}
		elems := make([]attr.Value, 0, len(t.Elements()))
		for _, e := range t.Elements() {
			elems = append(elems, nullUnknown(ctx, e))
		}
		if s, d := types.SetValue(t.ElementType(ctx), elems); !d.HasError() {
			return s
		}
	case types.Map:
		if t.IsUnknown() {
			return types.MapNull(t.ElementType(ctx))
		}
		if t.IsNull() {
			return t
		}
		elems := make(map[string]attr.Value, len(t.Elements()))
		for k, e := range t.Elements() {
			elems[k] = nullUnknown(ctx, e)
		}
		if m, d := types.MapValue(t.ElementType(ctx), elems); !d.HasError() {
			return m
		}
	case types.Object:
		if t.IsUnknown() {
			return types.ObjectNull(t.AttributeTypes(ctx))
		}
		if t.IsNull() {
			return t
		}
		attrs := make(map[string]attr.Value, len(t.Attributes()))
		for k, e := range t.Attributes() {
			attrs[k] = nullUnknown(ctx, e)
		}
		if o, d := types.ObjectValue(t.AttributeTypes(ctx), attrs); !d.HasError() {
			return o
		}
	case types.Dynamic:
		if t.IsUnknown() {
			return types.DynamicNull()
		}
	}
	return v
}
