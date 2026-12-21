package client

import (
	"context"
	"fmt"
)

// VectorSecretMask is the value the API returns in place of a stored secret
// option. Sending it back on update keeps the stored value.
const VectorSecretMask = "********"

// VectorSink represents a Vector log sink.
//
// Options holds both non-secret and secret options; the API encrypts secret
// options at rest and returns them as VectorSecretMask. Option values are
// usually strings, but the API also returns lists and objects for some keys.
type VectorSink struct {
	ID      int                    `json:"id,omitempty"`
	Name    string                 `json:"name"`
	Type    string                 `json:"type"`
	Source  string                 `json:"source,omitempty"`
	Options map[string]interface{} `json:"options"`
	Enabled bool                   `json:"enabled"`
}

// VectorPipeline is the response from GET /vector/pipeline (fields used here).
type VectorPipeline struct {
	// Sources maps each log source (corex, waf, mcp) to whether it is active.
	// The API derives this from enabled sinks; it cannot be set directly.
	Sources map[string]bool `json:"sources"`
	Sinks   []VectorSink    `json:"sinks"`
}

// ListVectorSinks lists all Vector sinks.
func (c *Client) ListVectorSinks(ctx context.Context) ([]VectorSink, error) {
	var sinks []VectorSink
	err := c.Get(ctx, "/vector/sinks", &sinks)
	return sinks, err
}

// GetVectorSink retrieves a Vector sink by ID. The API has no single-sink
// GET, so this lists sinks and filters.
func (c *Client) GetVectorSink(ctx context.Context, id int) (*VectorSink, error) {
	sinks, err := c.ListVectorSinks(ctx)
	if err != nil {
		return nil, err
	}
	for i := range sinks {
		if sinks[i].ID == id {
			return &sinks[i], nil
		}
	}
	return nil, &APIError{StatusCode: 404, Detail: fmt.Sprintf("vector sink %d not found", id)}
}

// CreateVectorSink creates a Vector sink and applies the config, which
// regenerates vector.toml.
func (c *Client) CreateVectorSink(ctx context.Context, s interface{}) (*VectorSink, error) {
	var result VectorSink
	err := c.CreateWithApply(ctx, "/vector/sinks", s, &result)
	if err != nil && !IsApplyError(err) {
		return nil, err
	}
	return &result, err
}

// UpdateVectorSink replaces a Vector sink by ID and applies the config.
func (c *Client) UpdateVectorSink(ctx context.Context, id int, s interface{}) (*VectorSink, error) {
	var result VectorSink
	err := c.UpdateWithApply(ctx, fmt.Sprintf("/vector/sinks/%d", id), s, &result)
	if err != nil && !IsApplyError(err) {
		return nil, err
	}
	return &result, err
}

// DeleteVectorSink deletes a Vector sink by ID and applies the config.
func (c *Client) DeleteVectorSink(ctx context.Context, id int) error {
	return c.DeleteWithApply(ctx, fmt.Sprintf("/vector/sinks/%d", id))
}

// GetVectorPipeline returns the Vector pipeline state, including the active
// log sources.
func (c *Client) GetVectorPipeline(ctx context.Context) (*VectorPipeline, error) {
	var p VectorPipeline
	if err := c.Get(ctx, "/vector/pipeline", &p); err != nil {
		return nil, err
	}
	return &p, nil
}
