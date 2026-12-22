package resources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/ne4u/terraform-provider-corex/internal/client"
)

// applyPendingKey is the private-state key set when an update was saved in
// coreX Manager but applying the configuration failed.
const applyPendingKey = "apply_pending"

// keepPriorOnApplyError handles an ApplyError from Update. The prior state is
// kept and the resource is flagged, so the next plan still shows the change
// and the next apply sends it again and retries the config apply. Without
// this, Read would pick up the saved values and Terraform would show no
// changes while HAProxy still runs the old config. It reports whether err
// was an ApplyError.
func keepPriorOnApplyError(ctx context.Context, err error, req resource.UpdateRequest, resp *resource.UpdateResponse) bool {
	if !client.IsApplyError(err) {
		return false
	}
	resp.State.Raw = req.State.Raw.Copy()
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, applyPendingKey, []byte("true"))...)
	return true
}

// clearApplyPending removes the flag after a successful update.
func clearApplyPending(ctx context.Context, resp *resource.UpdateResponse) {
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, applyPendingKey, nil)...)
}

// applyPending reports whether an earlier update's config apply failed. Read
// then keeps the prior state instead of refreshing it, so the pending change
// stays in the plan until an apply succeeds.
func applyPending(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) bool {
	if req.Private == nil {
		return false
	}
	b, diags := req.Private.GetKey(ctx, applyPendingKey)
	resp.Diagnostics.Append(diags...)
	if len(b) == 0 {
		return false
	}
	resp.Diagnostics.AddWarning("Configuration apply pending",
		"An earlier update was saved in coreX Manager, but applying the configuration failed. "+
			"The change stays in the plan so that the next apply sends it again and retries the configuration apply.")
	return true
}
