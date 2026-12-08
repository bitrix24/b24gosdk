package crm

import (
	"context"
	"encoding/json"
	"errors"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/restv3"
)

// Company holds common selected fields from a REST 3.0 client company. Fields
// omitted by Select have their Go zero values. Raw holds the complete item,
// including selected related objects and portal-specific custom fields.
type Company struct {
	ID           b24.ID          `json:"id,omitempty"`
	Title        string          `json:"title,omitempty"`
	TypeID       string          `json:"typeId,omitempty"`
	IndustryID   string          `json:"industryId,omitempty"`
	EmployeesID  string          `json:"employeesId,omitempty"`
	Revenue      *float64        `json:"revenue,omitempty"`
	CurrencyID   string          `json:"currencyId,omitempty"`
	AssignedByID b24.ID          `json:"assignedById,omitempty"`
	ContactsID   []b24.ID        `json:"contactsId,omitempty"`
	Phone        []FieldValue    `json:"phone,omitempty"`
	Email        []FieldValue    `json:"email,omitempty"`
	Web          []FieldValue    `json:"web,omitempty"`
	IM           []FieldValue    `json:"im,omitempty"`
	Opened       *bool           `json:"opened,omitempty"`
	HasPhone     *bool           `json:"hasPhone,omitempty"`
	HasEmail     *bool           `json:"hasEmail,omitempty"`
	Comments     string          `json:"comments,omitempty"`
	CreatedTime  string          `json:"createdTime,omitempty"`
	UpdatedTime  string          `json:"updatedTime,omitempty"`
	Raw          json.RawMessage `json:"-"`
}

// UnmarshalJSON decodes known fields and retains all fields in Raw. An explicit
// empty Select can produce an empty array for a row in the list response.
func (c *Company) UnmarshalJSON(data []byte) error {
	if c == nil {
		return errors.New("b24gosdk: cannot decode a nil company")
	}
	type company Company
	var decoded company
	if err := decodeItem(data, &decoded); err != nil {
		return err
	}
	decoded.Raw = append(json.RawMessage(nil), data...)
	*c = Company(decoded)
	return nil
}

// CompanyGetParams contains the company ID and the fields to return. Omit
// Select to use the portal's default projection. Include "id" when selecting
// other fields if the response needs the identifier.
type CompanyGetParams struct {
	ID     b24.ID
	Select []string
}

// CompanyListParams contains filters, field selection, ordering and pagination.
// A nil Select uses the portal's default projection. An empty non-nil Select
// asks for rows without fields.
type CompanyListParams struct {
	Select     []string
	Filter     restv3.Filter
	Order      restv3.Order
	Pagination *restv3.Pagination
}

// CompanyFields contains common editable fields. Extra can hold other REST
// fields, custom fields and explicit nulls. Non-nil typed fields take
// precedence over the corresponding keys in Extra.
type CompanyFields struct {
	Title        *string
	TypeID       *string
	IndustryID   *string
	EmployeesID  *string
	Revenue      *float64
	CurrencyID   *string
	AssignedByID *b24.ID
	// ContactsID replaces the linked contacts when non-nil. An empty slice
	// clears the links.
	ContactsID []b24.ID
	// Phone, Email, Web and IM replace the corresponding values when non-nil.
	// An empty slice clears all the corresponding values.
	Phone    []FieldValueInput
	Email    []FieldValueInput
	Web      []FieldValueInput
	IM       []FieldValueInput
	Opened   *bool
	Comments *string
	Extra    b24.Params
}

// CompanyAddParams holds the fields for a new company. Title is required by
// the portal and can be supplied through the typed field or Extra.
type CompanyAddParams = CompanyFields

// CompanyUpdateParams contains the company ID and the fields to change.
type CompanyUpdateParams struct {
	ID     b24.ID
	Fields CompanyFields
}

// CompanyGet retrieves a company using crm.company.get on REST 3.0.
func (c *Client) CompanyGet(ctx context.Context, params CompanyGetParams, opts ...b24.CallOption) (*Company, error) {
	return getItem[Company](ctx, c, "crm.company.get", params.ID, params.Select, opts...)
}

// CompanyList retrieves one page of companies using crm.company.list on REST
// 3.0. A page shorter than the effective limit is the last page.
func (c *Client) CompanyList(ctx context.Context, params CompanyListParams, opts ...b24.CallOption) ([]Company, error) {
	return listItems[Company](ctx, c, "crm.company.list", params.Select, params.Filter, params.Order, params.Pagination, opts...)
}

// CompanyAdd creates a company using crm.company.add on REST 3.0 and returns
// its ID.
func (c *Client) CompanyAdd(ctx context.Context, params CompanyAddParams, opts ...b24.CallOption) (b24.ID, error) {
	return addItem(ctx, c, "crm.company.add", params.values(), opts...)
}

// CompanyUpdate updates a company using crm.company.update on REST 3.0. The
// success flag confirms execution, including when no field value changed.
func (c *Client) CompanyUpdate(ctx context.Context, params CompanyUpdateParams, opts ...b24.CallOption) (bool, error) {
	return updateItem(ctx, c, "crm.company.update", params.ID, params.Fields.values(), opts...)
}

func (f CompanyFields) values() b24.Params {
	fields := copyFields(f.Extra)
	if f.Title != nil {
		fields["title"] = *f.Title
	}
	if f.TypeID != nil {
		fields["typeId"] = *f.TypeID
	}
	if f.IndustryID != nil {
		fields["industryId"] = *f.IndustryID
	}
	if f.EmployeesID != nil {
		fields["employeesId"] = *f.EmployeesID
	}
	if f.Revenue != nil {
		fields["revenue"] = *f.Revenue
	}
	if f.CurrencyID != nil {
		fields["currencyId"] = *f.CurrencyID
	}
	if f.AssignedByID != nil {
		fields["assignedById"] = *f.AssignedByID
	}
	if f.ContactsID != nil {
		fields["contactsId"] = f.ContactsID
	}
	if f.Phone != nil {
		fields["phone"] = f.Phone
	}
	if f.Email != nil {
		fields["email"] = f.Email
	}
	if f.Web != nil {
		fields["web"] = f.Web
	}
	if f.IM != nil {
		fields["im"] = f.IM
	}
	if f.Opened != nil {
		fields["opened"] = *f.Opened
	}
	if f.Comments != nil {
		fields["comments"] = *f.Comments
	}
	return fields
}
