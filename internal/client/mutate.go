package client

import (
	"context"
	"errors"
)

// ApplyError means the mutation itself succeeded but applying the resulting
// HAProxy configuration failed. Callers still get the mutated object, so the
// change can be recorded in Terraform state instead of being orphaned.
type ApplyError struct {
	Err error
}

func (e *ApplyError) Error() string {
	return "the change was saved in coreX Manager, but applying the configuration failed: " + e.Err.Error()
}

func (e *ApplyError) Unwrap() error { return e.Err }

// IsApplyError reports whether err is an *ApplyError.
func IsApplyError(err error) bool {
	var ae *ApplyError
	return errors.As(err, &ae)
}

// withApply runs a mutation function and then applies the HAProxy config.
// This is used for HAProxy control-plane resources (backends, listeners, WAF, etc.).
// MCP gateway resources should NOT use this — they auto-regenerate their config server-side.
func (c *Client) withApply(ctx context.Context, mutate func() error) error {
	if err := mutate(); err != nil {
		return err
	}
	if err := c.ApplyConfig(ctx); err != nil {
		return &ApplyError{Err: err}
	}
	return nil
}

// CreateWithApply performs a POST with auto-apply.
func (c *Client) CreateWithApply(ctx context.Context, path string, body, out interface{}) error {
	return c.withApply(ctx, func() error {
		return c.do(ctx, "POST", path, body, out)
	})
}

// UpdateWithApply performs a PUT with auto-apply.
func (c *Client) UpdateWithApply(ctx context.Context, path string, body, out interface{}) error {
	return c.withApply(ctx, func() error {
		return c.do(ctx, "PUT", path, body, out)
	})
}

// DeleteWithApply performs a DELETE with auto-apply. An object that is
// already gone counts as deleted; the config is still applied, so a delete
// whose apply failed earlier is completed on retry.
func (c *Client) DeleteWithApply(ctx context.Context, path string) error {
	return c.withApply(ctx, func() error {
		if err := c.do(ctx, "DELETE", path, nil, nil); err != nil && !IsNotFound(err) {
			return err
		}
		return nil
	})
}
