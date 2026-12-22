package resources

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ne4u/terraform-provider-corex/internal/client"
)

func TestOptionToAPI(t *testing.T) {
	if got, ok := optionToAPI(`{"X-Env":"prod"}`).(map[string]interface{}); !ok || got["X-Env"] != "prod" {
		t.Fatalf("JSON object option should be sent as an object, got %#v", got)
	}
	if got := optionToAPI("https://a,https://b"); got != "https://a,https://b" {
		t.Fatalf("plain option changed: %#v", got)
	}
	if got := optionToAPI("{not json"); got != "{not json" {
		t.Fatalf("invalid JSON should stay a string: %#v", got)
	}
}

func TestSameOptionValue(t *testing.T) {
	cases := []struct {
		configured string
		api        interface{}
		want       bool
	}{
		{"x", "x", true},
		{"x", "y", false},
		{"https://a, https://b", []interface{}{"https://a", "https://b"}, true},
		{"https://a", []interface{}{"https://a", "https://b"}, false},
		{`{"b": "2", "a": "1"}`, map[string]interface{}{"a": "1", "b": "2"}, true},
		{`{"a": "1"}`, map[string]interface{}{"a": "2"}, false},
		{"true", true, true},
		{"9200", float64(9200), true},
	}
	for _, c := range cases {
		if got := sameOptionValue(c.configured, c.api); got != c.want {
			t.Errorf("sameOptionValue(%q, %#v) = %v, want %v", c.configured, c.api, got, c.want)
		}
	}
}

func TestVectorSinkToAPIMergesSecrets(t *testing.T) {
	ctx := context.Background()
	m := vectorSinkModel{
		Name:    types.StringValue("dd"),
		Type:    types.StringValue("datadog_logs"),
		Source:  types.StringNull(),
		Enabled: types.BoolNull(),
		Options: goMapToString(ctx, map[string]string{"site": "datadoghq.eu"}),
		Secrets: goMapToString(ctx, map[string]string{"api_key": "k"}),
	}
	body, err := m.toAPI(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if body.Options["api_key"] != "k" || body.Options["site"] != "datadoghq.eu" {
		t.Fatalf("options not merged: %#v", body.Options)
	}
	if body.Source != "corex" || !body.Enabled {
		t.Fatalf("defaults not applied: source=%q enabled=%v", body.Source, body.Enabled)
	}

	m.Options = goMapToString(ctx, map[string]string{"api_key": "dup"})
	if _, err := m.toAPI(ctx); err == nil {
		t.Fatal("expected an error when a key is in both options and secrets")
	}
}

func TestVectorSinkFromAPIKeepsPlanStable(t *testing.T) {
	ctx := context.Background()
	m := vectorSinkModel{
		Source:  types.StringNull(),
		Enabled: types.BoolNull(),
		Options: goMapToString(ctx, map[string]string{
			"endpoints": "https://a, https://b",
			"password":  "configured-in-options",
			"headers":   `{"X-Env": "prod"}`,
		}),
		Secrets: goMapToString(ctx, map[string]string{"api_key": "k"}),
	}
	m.fromAPI(ctx, &client.VectorSink{
		ID: 7, Name: "es", Type: "elasticsearch", Source: "corex", Enabled: true,
		Options: map[string]interface{}{
			"endpoints": []interface{}{"https://a", "https://b"},
			"password":  client.VectorSecretMask,
			"api_key":   client.VectorSecretMask,
			"headers":   map[string]interface{}{"X-Env": "prod"},
			"untracked": client.VectorSecretMask,
		},
	}, true)

	if !m.Source.IsNull() || !m.Enabled.IsNull() {
		t.Fatalf("API defaults should keep unset attributes null: source=%v enabled=%v", m.Source, m.Enabled)
	}
	got := stringMapToGo(ctx, m.Options)
	want := map[string]string{
		"endpoints": "https://a, https://b",
		"password":  "configured-in-options",
		"headers":   `{"X-Env": "prod"}`,
	}
	if len(got) != len(want) {
		t.Fatalf("options = %#v, want %#v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("options[%q] = %q, want %q", k, got[k], v)
		}
	}
	if m.ID.ValueInt64() != 7 {
		t.Fatalf("id = %d", m.ID.ValueInt64())
	}
}

func TestVectorSinkFromAPIReportsDrift(t *testing.T) {
	ctx := context.Background()
	m := vectorSinkModel{
		Source:  types.StringNull(),
		Enabled: types.BoolNull(),
		Options: types.MapNull(types.StringType),
		Secrets: types.MapNull(types.StringType),
	}
	m.fromAPI(ctx, &client.VectorSink{
		ID: 1, Name: "h", Type: "http", Source: "waf", Enabled: false,
		Options: map[string]interface{}{"uri": "https://x"},
	}, true)
	if m.Source.ValueString() != "waf" || m.Enabled.ValueBool() {
		t.Fatalf("non-default values must be read back: source=%v enabled=%v", m.Source, m.Enabled)
	}
	if stringMapToGo(ctx, m.Options)["uri"] != "https://x" {
		t.Fatalf("options not read back: %v", m.Options)
	}
}

func TestVectorSourceMismatches(t *testing.T) {
	m := &vectorSourcesModel{
		Corex: types.BoolValue(true),
		Waf:   types.BoolValue(false),
		Mcp:   types.BoolNull(),
	}
	if d := vectorSourceMismatches(m, map[string]bool{"corex": true, "waf": false, "mcp": true}); d.WarningsCount() != 0 {
		t.Fatalf("expected no warnings, got %v", d)
	}
	d := vectorSourceMismatches(m, map[string]bool{"corex": false, "waf": true})
	if d.WarningsCount() != 2 || d.HasError() {
		t.Fatalf("expected 2 warnings and no errors, got %v", d)
	}
}

func TestVectorSinkApplyIgnoresServerAddedOptions(t *testing.T) {
	ctx := context.Background()
	for _, opts := range []types.Map{
		goMapToString(ctx, map[string]string{"uri": "https://x"}),
		types.MapNull(types.StringType),
	} {
		m := vectorSinkModel{Source: types.StringNull(), Enabled: types.BoolNull(), Options: opts, Secrets: types.MapNull(types.StringType)}
		m.fromAPI(ctx, &client.VectorSink{
			ID: 1, Name: "h", Type: "http", Source: "corex", Enabled: true,
			Options: map[string]interface{}{"uri": "https://x", "compression": "gzip"},
		}, false)
		if !m.Options.Equal(opts) {
			t.Errorf("after apply options = %v, want the planned %v", m.Options, opts)
		}
	}
}

func TestVectorSinkImportIDNumericFirst(t *testing.T) {
	sinks := []client.VectorSink{{ID: 3, Name: "a"}, {ID: 9, Name: "3"}, {ID: 4, Name: "logs"}}
	for in, want := range map[string]int{"3": 3, "logs": 4, "a": 3} {
		if got, ok := vectorSinkImportID(sinks, in); !ok || got != want {
			t.Errorf("import %q = %d, %v; want %d", in, got, ok, want)
		}
	}
	if _, ok := vectorSinkImportID(sinks, "7"); ok {
		t.Error("an unknown ID must not be imported")
	}
}
