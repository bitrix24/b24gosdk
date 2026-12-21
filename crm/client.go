// Package crm provides typed Bitrix24 CRM calls for REST 3.0.
package crm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/internal/rest"
	"github.com/bitrix24/b24gosdk/restv3"
)

// Client calls CRM methods using the SDK's REST transport.
type Client struct {
	core *b24.Core
}

// New creates a CRM client using a Core configured with a /rest/api/ URL.
// The methods return an error if the Core is unavailable or uses an older REST version.
func New(core *b24.Core) *Client {
	return &Client{core: core}
}

func getItem[T any](ctx context.Context, c *Client, method string, id b24.ID, selectFields []string, opts ...b24.CallOption) (*T, error) {
	request := b24.Params{"id": id}
	if selectFields != nil {
		request["select"] = selectFields
	}
	var result struct {
		Item *T `json:"item"`
	}
	if err := c.call(ctx, method, request, &result, opts...); err != nil {
		return nil, err
	}
	if result.Item == nil {
		return nil, fmt.Errorf("b24gosdk: %s: missing result.item", method)
	}
	return result.Item, nil
}

func listItems[T any](ctx context.Context, c *Client, method string, selectFields []string, filter restv3.Filter, order restv3.Order, pagination *restv3.Pagination, opts ...b24.CallOption) ([]T, error) {
	request := b24.Params{}
	if selectFields != nil {
		request["select"] = selectFields
	}
	if filter != nil {
		request["filter"] = filter
	}
	if len(order) != 0 {
		request["order"] = order
	}
	if pagination != nil {
		request["pagination"] = pagination
	}
	var result struct {
		Items []T `json:"items"`
	}
	if err := c.call(ctx, method, request, &result, opts...); err != nil {
		return nil, err
	}
	if result.Items == nil {
		return nil, fmt.Errorf("b24gosdk: %s: missing result.items", method)
	}
	return result.Items, nil
}

func addItem(ctx context.Context, c *Client, method string, fields b24.Params, opts ...b24.CallOption) (b24.ID, error) {
	var result struct {
		ID b24.ID `json:"id"`
	}
	if err := c.call(ctx, method, b24.Params{"fields": fields}, &result, opts...); err != nil {
		return 0, err
	}
	if result.ID <= 0 {
		return 0, fmt.Errorf("b24gosdk: %s: expected a positive result.id", method)
	}
	return result.ID, nil
}

func updateItem(ctx context.Context, c *Client, method string, id b24.ID, fields b24.Params, opts ...b24.CallOption) (bool, error) {
	return c.callBool(ctx, method, b24.Params{"id": id, "fields": fields}, opts...)
}

func (c *Client) callBool(ctx context.Context, method string, params b24.Params, opts ...b24.CallOption) (bool, error) {
	var result json.RawMessage
	if err := c.call(ctx, method, params, &result, opts...); err != nil {
		return false, err
	}
	raw, ok := b24.Unwrap(result, "result")
	if !ok || b24.Result(raw).Kind() != b24.KindBool {
		return false, fmt.Errorf("b24gosdk: %s: expected a boolean at result.result", method)
	}
	var success bool
	if err := json.Unmarshal(raw, &success); err != nil {
		return false, fmt.Errorf("b24gosdk: %s: decode result.result: %w", method, err)
	}
	return success, nil
}

func decodeItem(data []byte, into any) error {
	switch b24.Result(data).Kind() {
	case b24.KindObject:
		return json.Unmarshal(data, into)
	case b24.KindArray:
		// An explicit empty selection can return an empty array for each row.
		if b24.IsEmpty(data) {
			return nil
		}
	}
	return errors.New("b24gosdk: expected a CRM item object")
}

func copyFields(extra b24.Params) b24.Params {
	fields := make(b24.Params, len(extra))
	maps.Copy(fields, extra)
	return fields
}

func (c *Client) call(ctx context.Context, method string, params b24.Params, result any, opts ...b24.CallOption) error {
	if c == nil || c.core == nil || !rest.IsV3(c.core.BaseURL()) {
		return fmt.Errorf("b24gosdk: %s requires a REST 3.0 endpoint with /rest/api/", method)
	}
	raw, err := c.core.CallJSON(ctx, method, params, opts...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, result); err != nil {
		return fmt.Errorf("b24gosdk: %s: decode result: %w", method, err)
	}
	return nil
}
