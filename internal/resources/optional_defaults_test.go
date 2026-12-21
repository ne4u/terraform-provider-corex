package resources

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ne4u/terraform-provider-corex/internal/client"
)

func TestOrDefaultSendsDefaultWhenUnset(t *testing.T) {
	if got := *boolOrDefault(types.BoolNull(), true); !got {
		t.Error("null bool should send the default")
	}
	if got := *boolOrDefault(types.BoolValue(false), true); got {
		t.Error("configured false must be sent as false")
	}
	if got := *int64OrDefault(types.Int64Null(), 60); got != 60 {
		t.Errorf("null int64 sent %d", got)
	}
	if got := *stringOrDefault(types.StringValue("gcra"), "sliding"); got != "gcra" {
		t.Errorf("configured string sent %q", got)
	}
	if stringOrNil(types.StringNull()) != nil {
		t.Error("null string should be sent as null")
	}
}

func TestReadDefaultKeepsUnsetAttributesNull(t *testing.T) {
	tr, f := true, false
	if v := readBoolDefault(types.BoolNull(), &tr, true); !v.IsNull() {
		t.Error("unset attribute at the API default should stay null")
	}
	if v := readBoolDefault(types.BoolNull(), &f, true); v.IsNull() || v.ValueBool() {
		t.Error("unset attribute changed outside Terraform should be read back as drift")
	}
	if v := readBoolDefault(types.BoolValue(true), &tr, true); v.IsNull() || !v.ValueBool() {
		t.Error("configured value equal to the default must stay set")
	}
	s := "sliding"
	if v := readStringDefault(types.StringNull(), &s, "sliding"); !v.IsNull() {
		t.Error("unset string at default should stay null")
	}
	n := int64(31536000)
	if v := readInt64Default(types.Int64Value(31536000), &n, 31536000); v.ValueInt64() != n {
		t.Error("configured int64 lost")
	}
}

func TestWafRuleRateFieldsRoundTrip(t *testing.T) {
	m := wafRuleModel{
		RateEnabled:         types.BoolValue(true),
		RateEvents:          types.Int64Value(20),
		RateWindowSeconds:   types.Int64Null(),
		RateKey:             types.StringValue("header"),
		RateHeader:          types.StringValue("X-User"),
		RateAction:          types.StringNull(),
		RateDurationSeconds: types.Int64Value(300),
		RateConsistency:     types.StringNull(),
		RateAlgorithm:       types.StringValue("gcra"),
		HTTPMethods:         types.ListNull(types.StringType),
	}
	body := m.toAPI(t.Context())
	if !*body.RateEnabled || *body.RateEvents != 20 || *body.RateWindowSeconds != 60 ||
		*body.RateHeader != "X-User" || *body.RateAction != "block" || *body.RateAlgorithm != "gcra" {
		t.Fatalf("unexpected request body: %+v", body)
	}

	m.fromAPI(t.Context(), body)
	if !m.RateWindowSeconds.IsNull() || !m.RateAction.IsNull() || !m.RateConsistency.IsNull() {
		t.Error("unset rate attributes should stay null after reading API defaults")
	}
	if m.RateAlgorithm.ValueString() != "gcra" || m.RateHeader.ValueString() != "X-User" || m.RateEvents.ValueInt64() != 20 {
		t.Error("configured rate attributes not read back")
	}
}

func TestBackendHstsRoundTrip(t *testing.T) {
	m := backendModel{HstsPreload: types.BoolValue(true)}
	body := m.toAPI()
	if !*body.HstsEnabled || *body.HstsMaxAge != backendHstsMaxAgeDefault || !*body.HstsPreload {
		t.Fatalf("unexpected HSTS body: %+v", body)
	}
	off := false
	body.HstsEnabled = &off // changed outside Terraform
	m.fromAPI(&client.Backend{
		HstsEnabled: body.HstsEnabled, HstsMaxAge: body.HstsMaxAge,
		HstsIncludeSubdomains: body.HstsIncludeSubdomains, HstsPreload: body.HstsPreload,
	})
	if m.HstsEnabled.IsNull() || m.HstsEnabled.ValueBool() {
		t.Error("HSTS disabled outside Terraform should show as drift")
	}
	if !m.HstsMaxAge.IsNull() || !m.HstsIncludeSubdomains.IsNull() || !m.HstsPreload.ValueBool() {
		t.Error("unexpected HSTS state after read")
	}
}
