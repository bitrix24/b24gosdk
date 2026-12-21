package crm

import (
	"context"
	"encoding/json"
	"fmt"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/restv3"
)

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
	if err := decodeItem(data, &decoded); err != nil {
		return err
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

// DealUpdateParams identifies a deal and the fields to change. Non-nil typed
// fields override matching keys in Fields, including zero values and false.
// Use Fields for additional fields and explicit nulls where supported.
type DealUpdateParams struct {
	ID           b24.ID
	Title        *string
	CategoryID   *b24.ID
	StageID      *string
	AssignedByID *b24.ID
	Opened       *bool
	Fields       b24.Params
}

// DealGet retrieves a deal using crm.deal.get on REST 3.0.
func (c *Client) DealGet(ctx context.Context, params DealGetParams, opts ...b24.CallOption) (*Deal, error) {
	return getItem[Deal](ctx, c, "crm.deal.get", params.ID, params.Select, opts...)
}

// DealList retrieves one page of deals using crm.deal.list on REST 3.0. The
// response contains the rows on the requested page. A page shorter than the
// effective limit is the last page.
func (c *Client) DealList(ctx context.Context, params DealListParams, opts ...b24.CallOption) ([]Deal, error) {
	return listItems[Deal](ctx, c, "crm.deal.list", params.Select, params.Filter, params.Order, params.Pagination, opts...)
}

// DealAdd creates a deal using crm.deal.add on REST 3.0 and returns its ID.
func (c *Client) DealAdd(ctx context.Context, params DealAddParams, opts ...b24.CallOption) (b24.ID, error) {
	return addItem(ctx, c, "crm.deal.add", params.values(), opts...)
}

// DealUpdate updates a deal using crm.deal.update on REST 3.0. The success
// flag confirms execution, including when no field value changed.
func (c *Client) DealUpdate(ctx context.Context, params DealUpdateParams, opts ...b24.CallOption) (bool, error) {
	fields := DealAddParams{
		Title: params.Title, CategoryID: params.CategoryID, StageID: params.StageID,
		AssignedByID: params.AssignedByID, Opened: params.Opened, Fields: params.Fields,
	}
	return updateItem(ctx, c, "crm.deal.update", params.ID, fields.values(), opts...)
}

func (params DealAddParams) values() b24.Params {
	fields := copyFields(params.Fields)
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
	return fields
}
