// Package restv3 provides request parameters shared by typed REST 3.0 methods.
package restv3

import (
	"encoding/json"
	"errors"
)

// Pagination selects one page by page number or offset. Zero values omit the
// corresponding parameter and use the API's default. Pass Page (starting at 1)
// or Offset to choose where the page starts.
type Pagination struct {
	Page   int `json:"page,omitempty"`
	Limit  int `json:"limit,omitempty"`
	Offset int `json:"offset,omitempty"`
}

// Filter holds REST 3.0 conditions, for example Filter{[]any{"id", ">", 42}}.
// A condition's value and any nested groups follow the method's REST contract.
type Filter = []any

// Direction specifies how a sort field is ordered.
type Direction string

const (
	// Asc sorts in ascending order.
	Asc Direction = "ASC"
	// Desc sorts in descending order.
	Desc Direction = "DESC"
)

// Sort specifies one sort field and its direction.
type Sort struct {
	Field     string
	Direction Direction
}

// Order lists sort fields from highest to lowest priority. The API uses the
// order of keys in the JSON object, so a Go map would lose that priority.
type Order []Sort

// MarshalJSON encodes the sort fields in their original order.
func (o Order) MarshalJSON() ([]byte, error) {
	result := []byte{'{'}
	seen := make(map[string]struct{}, len(o))
	for i, sort := range o {
		if _, exists := seen[sort.Field]; exists {
			return nil, errors.New("b24gosdk: duplicate REST 3.0 sort field")
		}
		seen[sort.Field] = struct{}{}

		if i > 0 {
			result = append(result, ',')
		}
		field, _ := json.Marshal(sort.Field)
		direction, _ := json.Marshal(sort.Direction)
		result = append(result, field...)
		result = append(result, ':')
		result = append(result, direction...)
	}
	return append(result, '}'), nil
}
