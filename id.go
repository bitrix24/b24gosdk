package b24gosdk

import (
	"errors"
	"strconv"
)

// ID is an entity identifier that decodes from a JSON number OR a JSON string.
//
// # Why this type exists
//
// Bitrix24 is not consistent about the wire type of an identifier, and the
// inconsistency appears INSIDE a single workflow, not only between distant
// method families: disk.* answers with "ID": 6687 (a number) while tasks.*
// answers with "id": "3711" (a string). Both are identifiers, both are read in
// the same handler, and encoding/json refuses to put a string into an int field
// or a number into a string field. Without this type every caller writes the
// same dozen-line UnmarshalJSON — which is what happened twice while writing
// tutorials against this SDK.
//
// Declare the field as ID and the difference stops mattering:
//
//	var task struct {
//		ID    b24gosdk.ID `json:"id"`
//		Title string      `json:"title"`
//	}
//	err := json.Unmarshal(res.Result, &task)
//
// It also decodes a result that IS the identifier, which is what the add
// methods answer:
//
//	var dealID b24gosdk.ID
//	err := json.Unmarshal(res.Result, &dealID)
//
// An empty string and null decode to 0: an unset identifier is a normal answer
// from Bitrix24, not a malformed one. ID marshals back as a JSON number, so a
// decoded value can be sent straight back as a parameter.
type ID int64

// Int64 returns the identifier as an int64.
func (id ID) Int64() int64 { return int64(id) }

// String returns the identifier in base 10, for a parameter that wants a string.
func (id ID) String() string { return strconv.FormatInt(int64(id), 10) }

// IsZero reports whether the identifier is unset. Bitrix24 spells "unset" as 0,
// "" or null depending on the method; all three decode to a zero ID.
func (id ID) IsZero() bool { return id == 0 }

// MarshalJSON emits the identifier as a JSON number.
func (id ID) MarshalJSON() ([]byte, error) {
	return strconv.AppendInt(nil, int64(id), 10), nil
}

// UnmarshalJSON accepts a JSON number, a quoted number, an empty string or null.
// Anything else is an error: silently zeroing a value we do not understand would
// hide a changed API behind a plausible-looking 0.
func (id *ID) UnmarshalJSON(b []byte) error {
	n, err := parseFlexInt(b)
	if err != nil {
		return err
	}
	*id = ID(n)
	return nil
}

var errNotAnID = errors.New("b24gosdk: value is not an identifier")

// parseFlexInt is the one place that knows how Bitrix24 spells an integer.
func parseFlexInt(b []byte) (int64, error) {
	s := string(trimJSONSpace(b))
	if s == "" || s == "null" {
		return 0, nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
		if s == "" {
			return 0, nil
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, errNotAnID
	}
	return n, nil
}

func trimJSONSpace(b []byte) []byte {
	i, j := 0, len(b)
	for i < j && isJSONSpace(b[i]) {
		i++
	}
	for j > i && isJSONSpace(b[j-1]) {
		j--
	}
	return b[i:j]
}

func isJSONSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}
