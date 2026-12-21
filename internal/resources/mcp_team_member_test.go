package resources

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/ne4u/terraform-provider-corex/internal/client"
)

// A numeric "{team_id}:{user_id}" import must use those IDs directly, never a
// team or user that happens to be named with the same digits.
func TestMcpTeamMemberImportNumericIDs(t *testing.T) {
	ctx := context.Background()
	// Unreachable host: a numeric import must not need the API.
	cli, err := client.New(client.Config{Host: "http://127.0.0.1:1", Token: "x"})
	if err != nil {
		t.Fatal(err)
	}
	r := &McpTeamMemberResource{cli: cli}
	var sr resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sr)
	resp := &resource.ImportStateResponse{State: tfsdk.State{
		Schema: sr.Schema,
		Raw:    tftypes.NewValue(sr.Schema.Type().TerraformType(ctx), nil),
	}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "1:2"}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("import failed: %v", resp.Diagnostics)
	}
	var team, user types.Int64
	resp.State.GetAttribute(ctx, path.Root("team_id"), &team)
	resp.State.GetAttribute(ctx, path.Root("user_id"), &user)
	if team.ValueInt64() != 1 || user.ValueInt64() != 2 {
		t.Errorf("imported team_id=%v user_id=%v, want 1 and 2", team, user)
	}
}
