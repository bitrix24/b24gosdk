// Package crm provides typed Bitrix24 CRM calls for REST 3.0.
package crm

import (
	"context"
	"encoding/json"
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

// Deal holds common selected fields from a REST 3.0 deal. Fields omitted by
// Select have their Go zero values. Raw holds the complete item, including
// selected related objects and portal-specific custom fields.
type Deal struct {
	ID           b24.ID          `json:"id,omitempty"`
	Title        string          `json:"title,omitempty"`
	CategoryID   b24.ID          `json:"categoryId,omitempty"`
	StageID      string          `json:"stageId,omitempty"`
	AssignedByID b24.ID          `json:"assignedById,omitempty"`
	CompanyID    b24.ID          `json:"companyId,omitempty"`
	ContactsID   []b24.ID        `json:"contactsId,omitempty"`
	Opened       *bool           `json:"opened,omitempty"`
	Closed       *bool           `json:"closed,omitempty"`
	Opportunity  *float64        `json:"opportunity,omitempty"`
	CurrencyID   string          `json:"currencyId,omitempty"`
	CreatedTime  string          `json:"createdTime,omitempty"`
	UpdatedTime  string          `json:"updatedTime,omitempty"`
	Raw          json.RawMessage `json:"-"`
}

// UnmarshalJSON decodes known fields and retains all fields in Raw. An explicit
// empty Select can produce an empty array for a row in the list response.
func (d *Deal) UnmarshalJSON(data []byte) error {
	if d == nil {
		return fmt.Errorf("b24gosdk: cannot decode deal into nil receiver")
	}
	type deal Deal
	var decoded deal
	kind := b24.Result(data).Kind()
	switch {
	case kind == b24.KindObject:
		if err := json.Unmarshal(data, &decoded); err != nil {
			return err
		}
	case kind == b24.KindArray && b24.IsEmpty(data):
		// An explicit empty selection returned no fields for this deal.
	default:
		return fmt.Errorf("b24gosdk: expected a deal object")
	}
	decoded.Raw = append(json.RawMessage(nil), data...)
	*d = Deal(decoded)
	return nil
}

// DealGetParams contains the deal ID and the fields to return. Omit Select to
// use the portal's default projection. Include "id" when selecting other
// fields if the response needs the identifier.
type DealGetParams struct {
	ID     b24.ID
	Select []string
}

// DealListParams contains filters, field selection, ordering and pagination.
// A nil Select uses the portal's default projection. An empty non-nil Select
// asks for rows without fields.
type DealListParams struct {
	Select     []string
	Filter     restv3.Filter
	Order      restv3.Order
	Pagination *restv3.Pagination
}

// DealAddParams contains common editable fields. Use Fields for other values,
// such as custom fields named "UF_CRM_1687529546". Non-nil typed fields take
// precedence over the corresponding keys in Fields. The zero value of
// DealAddParams lets the portal apply its defaults.
type DealAddParams struct {
	Title        *string
	CategoryID   *b24.ID
	StageID      *string
	AssignedByID *b24.ID
	Opened       *bool
	Fields       b24.Params
}

// DealGet retrieves a deal using crm.deal.get on REST 3.0.
func (c *Client) DealGet(ctx context.Context, params DealGetParams, opts ...b24.CallOption) (*Deal, error) {
	const method = "crm.deal.get"
	request := b24.Params{"id": params.ID}
	if params.Select != nil {
		request["select"] = params.Select
	}
	var result struct {
		Item *Deal `json:"item"`
	}
	if err := c.call(ctx, method, request, &result, opts...); err != nil {
		return nil, err
	}
	if result.Item == nil {
		return nil, fmt.Errorf("b24gosdk: %s: missing result.item", method)
	}
	return result.Item, nil
}

// DealList retrieves one page of deals using crm.deal.list on REST 3.0. The
// response contains the rows on the requested page. A page shorter than the
// effective limit is the last page.
func (c *Client) DealList(ctx context.Context, params DealListParams, opts ...b24.CallOption) ([]Deal, error) {
	const method = "crm.deal.list"
	request := b24.Params{}
	if params.Select != nil {
		request["select"] = params.Select
	}
	if params.Filter != nil {
		request["filter"] = params.Filter
	}
	if len(params.Order) != 0 {
		request["order"] = params.Order
	}
	if params.Pagination != nil {
		request["pagination"] = params.Pagination
	}
	var result struct {
		Items []Deal `json:"items"`
	}
	if err := c.call(ctx, method, request, &result, opts...); err != nil {
		return nil, err
	}
	if result.Items == nil {
		return nil, fmt.Errorf("b24gosdk: %s: missing result.items", method)
	}
	return result.Items, nil
}

// DealAdd creates a deal using crm.deal.add on REST 3.0 and returns its ID.
func (c *Client) DealAdd(ctx context.Context, params DealAddParams, opts ...b24.CallOption) (b24.ID, error) {
	const method = "crm.deal.add"
	fields := make(b24.Params, len(params.Fields))
	maps.Copy(fields, params.Fields)
	if params.Title != nil {
		fields["title"] = *params.Title
	}
	if params.CategoryID != nil {
		fields["categoryId"] = *params.CategoryID
	}
	if params.StageID != nil {
		fields["stageId"] = *params.StageID
	}
	if params.AssignedByID != nil {
		fields["assignedById"] = *params.AssignedByID
	}
	if params.Opened != nil {
		fields["opened"] = *params.Opened
	}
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
