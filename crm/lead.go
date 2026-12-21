package crm

import (
	"context"
	"encoding/json"
	"errors"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/restv3"
)

// Lead holds common selected fields from a REST 3.0 lead. Fields
// omitted by Select have their Go zero values. Raw holds the complete item,
// including selected related objects and portal-specific custom fields.
type Lead struct {
	ID           b24.ID          `json:"id,omitempty"`
	Title        string          `json:"title,omitempty"`
	Name         string          `json:"name,omitempty"`
	SecondName   string          `json:"secondName,omitempty"`
	LastName     string          `json:"lastName,omitempty"`
	Post         string          `json:"post,omitempty"`
	CompanyTitle string          `json:"companyTitle,omitempty"`
	StageID      string          `json:"stageId,omitempty"`
	SourceID     string          `json:"sourceId,omitempty"`
	CurrencyID   string          `json:"currencyId,omitempty"`
	Comments     string          `json:"comments,omitempty"`
	Opportunity  *float64        `json:"opportunity,omitempty"`
	AssignedByID b24.ID          `json:"assignedById,omitempty"`
	Opened       *bool           `json:"opened,omitempty"`
	Phone        []FieldValue    `json:"phone,omitempty"`
	Email        []FieldValue    `json:"email,omitempty"`
	CreatedTime  string          `json:"createdTime,omitempty"`
	UpdatedTime  string          `json:"updatedTime,omitempty"`
	Raw          json.RawMessage `json:"-"`
}

// UnmarshalJSON decodes known fields and retains all fields in Raw. An explicit
// empty Select can produce an empty array for a row in the list response.
func (c *Lead) UnmarshalJSON(data []byte) error {
	if c == nil {
		return errors.New("b24gosdk: cannot decode a nil lead")
	}
	type lead Lead
	var decoded lead
	if err := decodeItem(data, &decoded); err != nil {
		return err
	}
	decoded.Raw = append(json.RawMessage(nil), data...)
	*c = Lead(decoded)
	return nil
}

// LeadGetParams contains the lead ID and the fields to return. Omit
// Select to use the portal's default projection. Include "id" when selecting
// other fields if the response needs the identifier.
type LeadGetParams struct {
	ID     b24.ID
	Select []string
}

// LeadListParams contains filters, field selection, ordering and pagination.
// A nil Select uses the portal's default projection. An empty non-nil Select
// asks for rows without fields.
type LeadListParams struct {
	Select     []string
	Filter     restv3.Filter
	Order      restv3.Order
	Pagination *restv3.Pagination
}

// LeadFields contains common editable fields. Extra can hold other REST
// fields, custom fields and explicit nulls. Non-nil typed fields take
// precedence over the corresponding keys in Extra. Non-nil Phone and Email
// replace the respective lists. An empty slice clears the list.
type LeadFields struct {
	Title        *string
	Name         *string
	SecondName   *string
	LastName     *string
	Post         *string
	CompanyTitle *string
	StageID      *string
	SourceID     *string
	CurrencyID   *string
	Comments     *string
	Opportunity  *float64
	AssignedByID *b24.ID
	Opened       *bool
	Phone        []FieldValueInput
	Email        []FieldValueInput
	Extra        b24.Params
}

// LeadAddParams holds the fields for a new lead. Title is required by
// the portal and can be supplied through the typed field or Extra.
type LeadAddParams = LeadFields

// LeadUpdateParams contains the lead ID and the fields to change.
type LeadUpdateParams struct {
	ID     b24.ID
	Fields LeadFields
}

// LeadGet retrieves a lead using crm.lead.get on REST 3.0.
func (c *Client) LeadGet(ctx context.Context, params LeadGetParams, opts ...b24.CallOption) (*Lead, error) {
	return getItem[Lead](ctx, c, "crm.lead.get", params.ID, params.Select, opts...)
}

// LeadList retrieves one page of leads using crm.lead.list on REST
// 3.0. A page shorter than the effective limit is the last page.
func (c *Client) LeadList(ctx context.Context, params LeadListParams, opts ...b24.CallOption) ([]Lead, error) {
	return listItems[Lead](ctx, c, "crm.lead.list", params.Select, params.Filter, params.Order, params.Pagination, opts...)
}

// LeadAdd creates a lead using crm.lead.add on REST 3.0 and returns
// its ID.
func (c *Client) LeadAdd(ctx context.Context, params LeadAddParams, opts ...b24.CallOption) (b24.ID, error) {
	return addItem(ctx, c, "crm.lead.add", params.values(), opts...)
}

// LeadUpdate updates a lead using crm.lead.update on REST 3.0. The
// success flag confirms execution, including when no field value changed.
func (c *Client) LeadUpdate(ctx context.Context, params LeadUpdateParams, opts ...b24.CallOption) (bool, error) {
	return updateItem(ctx, c, "crm.lead.update", params.ID, params.Fields.values(), opts...)
}

func (f LeadFields) values() b24.Params {
	fields := copyFields(f.Extra)
	if f.Title != nil {
		fields["title"] = *f.Title
	}
	if f.Name != nil {
		fields["name"] = *f.Name
	}
	if f.SecondName != nil {
		fields["secondName"] = *f.SecondName
	}
	if f.LastName != nil {
		fields["lastName"] = *f.LastName
	}
	if f.Post != nil {
		fields["post"] = *f.Post
	}
	if f.CompanyTitle != nil {
		fields["companyTitle"] = *f.CompanyTitle
	}
	if f.StageID != nil {
		fields["stageId"] = *f.StageID
	}
	if f.SourceID != nil {
		fields["sourceId"] = *f.SourceID
	}
	if f.CurrencyID != nil {
		fields["currencyId"] = *f.CurrencyID
	}
	if f.Comments != nil {
		fields["comments"] = *f.Comments
	}
	if f.Opportunity != nil {
		fields["opportunity"] = *f.Opportunity
	}
	if f.AssignedByID != nil {
		fields["assignedById"] = *f.AssignedByID
	}
	if f.Opened != nil {
		fields["opened"] = *f.Opened
	}
	if f.Phone != nil {
		fields["phone"] = f.Phone
	}
	if f.Email != nil {
		fields["email"] = f.Email
	}
	return fields
}
