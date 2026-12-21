package crm

import (
	"context"
	"encoding/json"
	"errors"

	b24 "github.com/bitrix24/b24gosdk"
)

// FieldListParams selects metadata properties (for example, name and type)
// for every field. CRM field.list does not support pagination.
// An omitted or empty Select requests all properties.
type FieldListParams struct {
	Select []string
}

// Field describes a CRM field. Unselected properties have Go zero values.
// Raw preserves the complete metadata returned for this field.
type Field struct {
	Name            string                `json:"name,omitempty"`
	Type            string                `json:"type,omitempty"`
	ElementType     *string               `json:"elementType,omitempty"`
	Multiple        *bool                 `json:"multiple,omitempty"`
	Title           *string               `json:"title,omitempty"`
	Description     *string               `json:"description,omitempty"`
	ValidationRules []FieldValidationRule `json:"validationRules,omitempty"`
	RequiredGroups  []string              `json:"requiredGroups,omitempty"`
	Filterable      *bool                 `json:"filterable,omitempty"`
	Sortable        *bool                 `json:"sortable,omitempty"`
	Editable        *bool                 `json:"editable,omitempty"`
	Raw             json.RawMessage       `json:"-"`
}

// FieldValidationRule describes a validation rule. Parameters may be an
// object with rule-specific keys or an empty array.
type FieldValidationRule struct {
	Name       string          `json:"name"`
	Parameters json.RawMessage `json:"parameters"`
}

// UnmarshalJSON decodes the selected properties and preserves the complete field.
func (f *Field) UnmarshalJSON(data []byte) error {
	if f == nil {
		return errors.New("b24gosdk: cannot decode a nil field")
	}
	if b24.Result(data).Kind() != b24.KindObject {
		return errors.New("b24gosdk: expected a CRM field object")
	}
	type field Field
	var decoded field
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	decoded.Raw = append(json.RawMessage(nil), data...)
	*f = Field(decoded)
	return nil
}

// DealFieldList returns field definitions from crm.deal.field.list on REST 3.0.
func (c *Client) DealFieldList(ctx context.Context, params FieldListParams, opts ...b24.CallOption) ([]Field, error) {
	return listItems[Field](ctx, c, "crm.deal.field.list", params.Select, nil, nil, nil, opts...)
}

// LeadFieldList returns field definitions from crm.lead.field.list on REST 3.0.
func (c *Client) LeadFieldList(ctx context.Context, params FieldListParams, opts ...b24.CallOption) ([]Field, error) {
	return listItems[Field](ctx, c, "crm.lead.field.list", params.Select, nil, nil, nil, opts...)
}

// ContactFieldList returns field definitions from crm.contact.field.list on REST 3.0.
func (c *Client) ContactFieldList(ctx context.Context, params FieldListParams, opts ...b24.CallOption) ([]Field, error) {
	return listItems[Field](ctx, c, "crm.contact.field.list", params.Select, nil, nil, nil, opts...)
}

// CompanyFieldList returns field definitions from crm.company.field.list on REST 3.0.
func (c *Client) CompanyFieldList(ctx context.Context, params FieldListParams, opts ...b24.CallOption) ([]Field, error) {
	return listItems[Field](ctx, c, "crm.company.field.list", params.Select, nil, nil, nil, opts...)
}
