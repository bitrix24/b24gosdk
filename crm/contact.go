package crm

import (
	"context"
	"encoding/json"
	"errors"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/restv3"
)

// Contact holds common selected fields from a REST 3.0 contact. Unselected
// fields have their Go zero values. Raw holds the complete item, including
// selected related objects and portal-specific custom fields.
type Contact struct {
	ID           b24.ID          `json:"id,omitempty"`
	Name         string          `json:"name,omitempty"`
	SecondName   string          `json:"secondName,omitempty"`
	LastName     string          `json:"lastName,omitempty"`
	Title        string          `json:"title,omitempty"`
	Post         string          `json:"post,omitempty"`
	BirthdayTime *string         `json:"birthdayTime,omitempty"`
	CompanyID    b24.ID          `json:"companyId,omitempty"`
	CompaniesID  []b24.ID        `json:"companiesId,omitempty"`
	AssignedByID b24.ID          `json:"assignedById,omitempty"`
	Opened       *bool           `json:"opened,omitempty"`
	Export       *bool           `json:"export,omitempty"`
	Phone        []FieldValue    `json:"phone,omitempty"`
	Email        []FieldValue    `json:"email,omitempty"`
	Web          []FieldValue    `json:"web,omitempty"`
	IM           []FieldValue    `json:"im,omitempty"`
	CreatedTime  string          `json:"createdTime,omitempty"`
	UpdatedTime  string          `json:"updatedTime,omitempty"`
	Raw          json.RawMessage `json:"-"`
}

// FieldValue is a phone number, email address, website or messenger value
// returned by the CRM REST 3.0 methods.
type FieldValue struct {
	ID          b24.ID `json:"id,omitempty"`
	ValueTypeID string `json:"valueTypeId,omitempty"`
	Value       string `json:"value,omitempty"`
}

// FieldValueInput is a CRM phone, email, website or messenger value to write.
// An empty ValueTypeID lets the portal use the field's default value type.
type FieldValueInput struct {
	ValueTypeID string `json:"valueTypeId,omitempty"`
	Value       string `json:"value"`
}

// UnmarshalJSON decodes known fields and preserves the complete item in Raw.
func (c *Contact) UnmarshalJSON(data []byte) error {
	if c == nil {
		return errors.New("b24gosdk: cannot decode a nil contact")
	}
	type contact Contact
	var decoded contact
	if err := decodeItem(data, &decoded); err != nil {
		return err
	}
	decoded.Raw = append(json.RawMessage(nil), data...)
	*c = Contact(decoded)
	return nil
}

// ContactGetParams selects a contact by ID. A nil Select uses the portal's
// default projection. Include "id" in an explicit projection to receive it.
type ContactGetParams struct {
	ID     b24.ID
	Select []string
}

// ContactListParams contains filters, field selection, ordering and pagination.
// A nil Select uses the portal's default projection. An empty non-nil Select
// asks for rows without fields.
type ContactListParams struct {
	Select     []string
	Filter     restv3.Filter
	Order      restv3.Order
	Pagination *restv3.Pagination
}

// ContactFields contains common editable REST 3.0 contact fields. On update,
// omitted fields keep their current values. Non-nil typed fields take
// precedence over Extra, which accepts other editable fields and explicit nulls.
// Non-nil CompaniesID, Phone, Email, Web and IM slices replace the corresponding
// lists. A non-nil empty slice clears the list.
type ContactFields struct {
	Name       *string
	SecondName *string
	LastName   *string
	Post       *string
	// BirthdayTime uses the YYYY-MM-DD date format.
	BirthdayTime *string
	CompaniesID  []b24.ID
	AssignedByID *b24.ID
	Opened       *bool
	Export       *bool
	Phone        []FieldValueInput
	Email        []FieldValueInput
	Web          []FieldValueInput
	IM           []FieldValueInput
	Extra        b24.Params
}

// ContactAddParams contains the fields for a new contact. Bitrix24 requires
// at least one of name or lastName.
type ContactAddParams = ContactFields

// ContactUpdateParams identifies a contact and the fields to update.
type ContactUpdateParams struct {
	ID     b24.ID
	Fields ContactFields
}

func (f ContactFields) params() b24.Params {
	fields := copyFields(f.Extra)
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
	if f.BirthdayTime != nil {
		fields["birthdayTime"] = *f.BirthdayTime
	}
	if f.CompaniesID != nil {
		fields["companiesId"] = f.CompaniesID
	}
	if f.AssignedByID != nil {
		fields["assignedById"] = *f.AssignedByID
	}
	if f.Opened != nil {
		fields["opened"] = *f.Opened
	}
	if f.Export != nil {
		fields["export"] = *f.Export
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
	return fields
}

// ContactGet retrieves a contact using crm.contact.get on REST 3.0.
func (c *Client) ContactGet(ctx context.Context, params ContactGetParams, opts ...b24.CallOption) (*Contact, error) {
	return getItem[Contact](ctx, c, "crm.contact.get", params.ID, params.Select, opts...)
}

// ContactList retrieves one page of contacts using crm.contact.list on REST 3.0.
func (c *Client) ContactList(ctx context.Context, params ContactListParams, opts ...b24.CallOption) ([]Contact, error) {
	return listItems[Contact](ctx, c, "crm.contact.list", params.Select, params.Filter, params.Order, params.Pagination, opts...)
}

// ContactAdd creates a contact using crm.contact.add on REST 3.0 and returns its ID.
func (c *Client) ContactAdd(ctx context.Context, params ContactAddParams, opts ...b24.CallOption) (b24.ID, error) {
	return addItem(ctx, c, "crm.contact.add", params.params(), opts...)
}

// ContactUpdate applies the supplied fields using crm.contact.update on REST 3.0.
// A true result indicates the portal accepted the request, including a request
// whose field values already match the stored contact.
func (c *Client) ContactUpdate(ctx context.Context, params ContactUpdateParams, opts ...b24.CallOption) (bool, error) {
	return updateItem(ctx, c, "crm.contact.update", params.ID, params.Fields.params(), opts...)
}
