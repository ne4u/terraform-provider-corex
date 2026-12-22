package resources

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ne4u/terraform-provider-corex/internal/client"
)

func bodyJSON(t *testing.T, body map[string]interface{}) map[string]interface{} {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]interface{}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRequestBodyOmitsUnsetAndServerManagedFields(t *testing.T) {
	plan := backendModel{
		ID:               types.Int64Unknown(),
		Name:             types.StringValue("web"),
		Mode:             types.StringValue("http"),
		Protocol:         types.StringUnknown(),
		Retries:          types.Int64Value(0),
		StickySessions:   types.BoolValue(false),
		CookieName:       types.StringNull(),
		HstsEnabled:      types.BoolNull(),
		HstsPreload:      types.BoolNull(),
		HstsMaxAge:       types.Int64Null(),
		HealthCheckURI:   types.StringUnknown(),
		StickTableExpire: types.StringUnknown(),
	}
	body := bodyJSON(t, requestBody(&plan, plan.toAPI(), "hsts_enabled", "hsts_preload", "hsts_max_age"))

	for _, k := range []string{"id", "protocol", "cookie_name", "health_check_uri", "servers", "options", "haproxy_options", "fcgi_app_id", "timeout_queue", "created_at", "updated_at"} {
		if _, ok := body[k]; ok {
			t.Errorf("%q should not be sent, got %v", k, body[k])
		}
	}
	// Configured values are sent even when they are Go zero values.
	if v, ok := body["retries"]; !ok || v.(float64) != 0 {
		t.Errorf("configured retries=0 must be sent, got %v", body["retries"])
	}
	if v, ok := body["sticky_sessions"]; !ok || v.(bool) {
		t.Errorf("configured sticky_sessions=false must be sent, got %v", body["sticky_sessions"])
	}
	// Default-reset attributes are always sent with their defaults.
	if body["hsts_enabled"] != true || body["hsts_preload"] != false || body["hsts_max_age"].(float64) != 31536000 {
		t.Errorf("hsts defaults not sent: %v %v %v", body["hsts_enabled"], body["hsts_preload"], body["hsts_max_age"])
	}
	if body["name"] != "web" {
		t.Errorf("name = %v", body["name"])
	}
}

func TestRequestBodyNestedSlices(t *testing.T) {
	plan := backendModel{
		Name: types.StringValue("web"),
		Mode: types.StringValue("http"),
		HaproxyOptions: []haproxyOptionModel{{
			Target:    types.StringUnknown(),
			Directive: types.StringValue("option"),
			Value:     types.StringValue("httplog"),
			Enabled:   types.BoolUnknown(),
		}},
	}
	body := bodyJSON(t, requestBody(&plan, plan.toAPI()))
	opts, ok := body["haproxy_options"].([]interface{})
	if !ok || len(opts) != 1 {
		t.Fatalf("haproxy_options = %v", body["haproxy_options"])
	}
	o := opts[0].(map[string]interface{})
	if _, ok := o["target"]; ok {
		t.Error("unset nested target must be left to the server default")
	}
	if _, ok := o["enabled"]; ok {
		t.Error("unset nested enabled must be left to the server default (true), not sent as false")
	}
	if o["directive"] != "option" || o["value"] != "httplog" {
		t.Errorf("nested option = %v", o)
	}

	// An explicitly empty list is sent (it clears the options).
	plan.HaproxyOptions = []haproxyOptionModel{}
	body = bodyJSON(t, requestBody(&plan, plan.toAPI()))
	if v, ok := body["haproxy_options"].([]interface{}); !ok || len(v) != 0 {
		t.Errorf("empty haproxy_options should be sent as [], got %v", body["haproxy_options"])
	}
}

func TestRequestBodySecurityListEntries(t *testing.T) {
	unmanaged := asnListModel{Name: types.StringValue("l"), Description: types.StringUnknown()}
	body := bodyJSON(t, requestBody(&unmanaged, unmanaged.toAPI()))
	if _, ok := body["entries"]; ok {
		t.Error("entries not configured must not be sent (they may be managed by entry resources)")
	}
	cleared := asnListModel{Name: types.StringValue("l"), Entries: []securityListEntryModel{}}
	body = bodyJSON(t, requestBody(&cleared, cleared.toAPI()))
	if v, ok := body["entries"].([]interface{}); !ok || len(v) != 0 {
		t.Errorf("entries = [] must be sent to clear the list, got %v", body["entries"])
	}
}

func TestRequestItemsPrunesUnknownNested(t *testing.T) {
	models := []haproxyOptionModel{{
		Target:    types.StringValue("bind"),
		Directive: types.StringValue("d"),
		Value:     types.StringValue("v"),
		Enabled:   types.BoolUnknown(),
	}}
	items := requestItems(models, haproxyOptionsToAPI(models))
	o := items[0].(map[string]interface{})
	if _, ok := o["enabled"]; ok {
		t.Error("unknown enabled must not be sent")
	}
	if o["target"] != "bind" {
		t.Errorf("target = %v", o["target"])
	}
}

func TestSetStateResolvesUnknowns(t *testing.T) {
	ctx := context.Background()
	m := haConfigModel{
		HaTopology:          types.StringUnknown(),
		ValkeySentinelHosts: types.ListUnknown(types.StringType),
		HaproxyInstances: []haproxyInstanceModel{{
			Name: types.StringValue("a"), URL: types.StringValue("u"), User: types.StringUnknown(),
		}},
	}
	resolveUnknowns(ctx, reflectValue(&m))
	if !m.HaTopology.IsNull() || !m.ValkeySentinelHosts.IsNull() || !m.HaproxyInstances[0].User.IsNull() {
		t.Errorf("unknowns not resolved: %v %v %v", m.HaTopology, m.ValkeySentinelHosts, m.HaproxyInstances[0].User)
	}
	if m.HaproxyInstances[0].Name.ValueString() != "a" {
		t.Error("known values must be kept")
	}

	obj := types.ObjectValueMust(map[string]attr.Type{"a": types.StringType}, map[string]attr.Value{"a": types.StringUnknown()})
	got := nullUnknown(ctx, obj).(types.Object)
	if !got.Attributes()["a"].IsNull() {
		t.Error("nested unknown in object not resolved")
	}
}

func TestJSONFromAPIKeepsEquivalentFormatting(t *testing.T) {
	prior := types.StringValue("{ \"b\": 1,\n  \"a\": [\"x\"] }")
	if got := jsonFromAPI(prior, map[string]interface{}{"a": []interface{}{"x"}, "b": float64(1)}); got != prior {
		t.Errorf("equivalent JSON should keep the configured string, got %v", got)
	}
	if got := jsonFromAPI(prior, map[string]interface{}{"b": float64(2)}); got.ValueString() != `{"b":2}` {
		t.Errorf("changed JSON should be read back, got %v", got)
	}
}

func TestNotFoundUsesStatusCode(t *testing.T) {
	if !notFound(&client.APIError{StatusCode: 404, Detail: "x"}) {
		t.Error("404 should be not found")
	}
	if notFound(&client.APIError{StatusCode: 422, Detail: "backend not found"}) {
		t.Error("a 422 mentioning 'not found' is not a missing resource")
	}
	if notFound(&client.ApplyError{Err: &client.APIError{StatusCode: 500}}) {
		t.Error("apply errors are not not-found")
	}
	if notFound(&client.ApplyError{Err: &client.APIError{StatusCode: 404}}) {
		t.Error("a 404 from the config apply must not drop the resource from state")
	}
}

func TestHaReplicasAliasDecidesUpdate(t *testing.T) {
	// If agent_ha_replicas were Computed it would be unknown on create, get
	// filled from the API and then win over the alias on every later update.
	var sr resource.SchemaResponse
	(&HaConfigResource{}).Schema(context.Background(), resource.SchemaRequest{}, &sr)
	for _, name := range []string{"agent_ha_replicas", "coraza_ha_replicas"} {
		if sr.Schema.Attributes[name].IsComputed() {
			t.Fatalf("%s must not be computed", name)
		}
	}
	// Only the deprecated alias is configured; agent_ha_replicas stays null
	// after a read, so a later change to the alias is what gets sent.
	m := &haConfigModel{AgentHaReplicas: types.Int64Null(), CorazaHaReplicas: types.Int64Value(2)}
	n := 2
	m.fromAPI(context.Background(), &client.HaConfig{AgentHaReplicas: &n})
	if !m.AgentHaReplicas.IsNull() {
		t.Fatalf("agent_ha_replicas should stay null, got %v", m.AgentHaReplicas)
	}
	m.CorazaHaReplicas = types.Int64Value(5)
	cfg := m.toAPI(context.Background())
	if cfg.AgentHaReplicas == nil || *cfg.AgentHaReplicas != 5 {
		t.Fatalf("expected 5 replicas, got %v", cfg.AgentHaReplicas)
	}
}

func TestApiKeyListEmptyDescriptionIsSent(t *testing.T) {
	m := &apiArmorApiKeyListModel{Name: types.StringValue("k"), Description: types.StringValue("")}
	l := m.toAPI()
	if l.Description == nil || *l.Description != "" {
		t.Fatalf("an empty description must be sent to clear it, got %v", l.Description)
	}
	m.Description = types.StringUnknown()
	if m.toAPI().Description != nil {
		t.Fatal("an unset description must not be sent")
	}
}

func reflectValue(v interface{}) reflect.Value { return reflect.ValueOf(v) }
