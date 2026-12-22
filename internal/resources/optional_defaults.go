package resources

import "github.com/hashicorp/terraform-plugin-framework/types"

// Helpers for optional, non-computed attributes whose API field has a
// server-side default.
//
// When the configuration leaves such an attribute unset, the provider sends
// the API default (so removing it from configuration resets it) and keeps
// it null in state while the API still reports the default (so plans stay
// clean). Any other value is read back, so drift made outside Terraform
// shows up in the plan.

func boolOrDefault(v types.Bool, def bool) *bool {
	if v.IsNull() || v.IsUnknown() {
		return &def
	}
	b := v.ValueBool()
	return &b
}

func int64OrDefault(v types.Int64, def int64) *int64 {
	if v.IsNull() || v.IsUnknown() {
		return &def
	}
	i := v.ValueInt64()
	return &i
}

func stringOrDefault(v types.String, def string) *string {
	if v.IsNull() || v.IsUnknown() {
		return &def
	}
	s := v.ValueString()
	return &s
}

// stringOrNil is for fields whose API default is null.
func stringOrNil(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

func readBoolDefault(prior types.Bool, api *bool, def bool) types.Bool {
	if api == nil || (prior.IsNull() && *api == def) {
		return types.BoolNull()
	}
	return types.BoolValue(*api)
}

func readInt64Default(prior types.Int64, api *int64, def int64) types.Int64 {
	if api == nil || (prior.IsNull() && *api == def) {
		return types.Int64Null()
	}
	return types.Int64Value(*api)
}

func readStringDefault(prior types.String, api *string, def string) types.String {
	if api == nil || (prior.IsNull() && *api == def) {
		return types.StringNull()
	}
	return types.StringValue(*api)
}

func readStringOrNil(api *string) types.String {
	if api == nil {
		return types.StringNull()
	}
	return types.StringValue(*api)
}
