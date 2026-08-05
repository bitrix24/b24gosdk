package b24gosdk

import "encoding/json"

// Unwrap returns the value at path inside a JSON object result.
//
// # Why this exists
//
// Many methods wrap their payload in a single-key object: tasks.* answers
// {"task": {...}}, disk.* answers {"file": {...}}, catalog.* answers
// {"products": [...]}, crm.item.add answers {"item": {...}}. Without Unwrap
// every such call needs a throwaway struct whose only job is to hold that one
// field — a cost that showed up in five of the twelve tutorials written against
// this SDK.
//
//	res, err := client.Core().Call(ctx, "tasks.task.get", map[string]any{"taskId": 42})
//	raw, ok := b24gosdk.Unwrap(res.Result, "task")
//	if !ok {
//		return fmt.Errorf("no task in result")
//	}
//	var t MyTask
//	err = json.Unmarshal(raw, &t)
//
// Several keys walk deeper: Unwrap(res.Result, "task", "creator", "id"). Zero
// keys return the input unchanged.
//
// ok is false when a segment is missing or is reached on a value that is not a
// JSON object. Keys match EXACTLY: Bitrix24 renames fields between request and
// response (select takes UF_TASK_WEBDAV_FILES, the answer carries
// ufTaskWebdavFiles), and a fuzzy default would turn such a rename into a
// silent nil instead of a visible miss. Use UnwrapFold when the spelling
// differs, or Keys to see what actually came back.
func Unwrap(raw json.RawMessage, path ...string) (json.RawMessage, bool) {
	cur := raw
	for _, k := range path {
		v, ok := objectField(cur, k)
		if !ok {
			return nil, false
		}
		cur = v
	}
	return cur, true
}

// UnwrapFold is Unwrap for the case where the portal renamed the field: it
// matches ignoring ASCII case AND underscores, so UF_TASK_WEBDAV_FILES finds
// ufTaskWebdavFiles.
//
// Matching loosely is right for that case and wrong as a default, because a
// loose match can quietly pick a neighbouring field — so it is opt-in and named
// so the looseness is visible at the call site. An exact match always wins.
//
// If two different keys normalise to the same string, UnwrapFold reports NOT
// FOUND rather than choosing one: an ambiguous match is exactly where a silent
// wrong value would come from. Use Keys and Unwrap to disambiguate.
func UnwrapFold(raw json.RawMessage, path ...string) (json.RawMessage, bool) {
	cur := raw
	for _, k := range path {
		v, ok := objectFieldFold(cur, k)
		if !ok {
			return nil, false
		}
		cur = v
	}
	return cur, true
}

// Keys lists the field names of a JSON object, in no particular order.
//
// It exists for the position Unwrap's exact matching can leave you in: the field
// is not spelled the way the request spelled it, and you need to see what the
// portal actually returned. ok is false when the value is not a JSON object.
func Keys(raw json.RawMessage) ([]string, bool) {
	m, ok := objectOf(raw)
	if !ok {
		return nil, false
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys, true
}

// IsEmpty reports whether a JSON value carries nothing usable.
//
// Bitrix24 spells "this field is empty" in at least five ways, and which one you
// get depends on the method and on the field's type: an unset user field comes
// back as null, as "", or as false, and an empty collection comes back as [] or
// {}. Checking each shape by hand takes five comparisons at every call site, and
// missing one produces a decode error on data that is simply absent.
//
// IsEmpty is true for: no value at all, null, "", false, [] and {}.
// It is false for 0 — a numeric zero is a value, not an absence.
func IsEmpty(raw json.RawMessage) bool {
	s := trimJSONSpace(raw)
	switch {
	case len(s) == 0, string(s) == "null", string(s) == `""`, string(s) == "false":
		return true
	case s[0] == '[' || s[0] == '{':
		if len(s) < 2 {
			return true
		}
		return len(trimJSONSpace(s[1:len(s)-1])) == 0
	default:
		return false
	}
}

// Result is a raw JSON value from a response, with the shape question attached.
//
// json.RawMessage converts into it, so it is reached by conversion at the point
// the question comes up rather than by changing what a call returns:
//
//	switch b24gosdk.Result(raw).Kind() {
//	case b24gosdk.KindArray:
//		…
//	}
type Result []byte

// Kind names the JSON shape of a value.
type Kind uint8

// The JSON shapes, plus KindInvalid for a value that is not JSON at all.
const (
	KindInvalid Kind = iota
	KindNull
	KindBool
	KindNumber
	KindString
	KindArray
	KindObject
)

// String renders a Kind for an error message.
func (k Kind) String() string {
	switch k {
	case KindNull:
		return "null"
	case KindBool:
		return "bool"
	case KindNumber:
		return "number"
	case KindString:
		return "string"
	case KindArray:
		return "array"
	case KindObject:
		return "object"
	default:
		return "invalid"
	}
}

// Kind reports the JSON shape of the value.
//
// # Why this exists
//
// One Bitrix24 field answers with more than one shape, and which one you get
// depends on the DATA rather than on the method. A single-value product
// property comes back as an object and a multiple one as an array of the same
// objects; a list result is an array until the method wraps it in an object;
// and a single-value list property that has only one list value is silently
// reclassified as a Yes/No field, whose value arrives as the bare string "N".
// Decoding without asking first turns each of those into "cannot unmarshal
// object into Go value of type []T" — an error about Go, at the wrong layer,
// for a portal fact.
//
// Kind is the question IsEmpty does not answer. IsEmpty says whether anything
// is there, across the five ways Bitrix24 spells emptiness; Kind says what is
// there, so the right decode can be chosen:
//
//	switch b24gosdk.Result(raw).Kind() {
//	case b24gosdk.KindArray:
//		err = json.Unmarshal(raw, &values)
//	case b24gosdk.KindObject:
//		var one value
//		err = json.Unmarshal(raw, &one)
//		values = []value{one}
//	case b24gosdk.KindNull:
//		values = nil
//	default:
//		err = fmt.Errorf("%s came back as a %v", field, b24gosdk.Result(raw).Kind())
//	}
//
// # It reads the leading token, and does not validate
//
// Kind answers from the first token, so a truncated array still reports
// KindArray. That is deliberate: the decode that follows is the validator and
// reports malformed input with a position, which a shape check cannot. What
// Kind guarantees is the dispatch — that json.Unmarshal is handed a target that
// matches what actually arrived. The three literals are matched WHOLE, so a
// value beginning with n, t or f but spelling something else is KindInvalid
// rather than a null or a bool.
func (r Result) Kind() Kind {
	s := trimJSONSpace(r)
	if len(s) == 0 {
		return KindInvalid
	}
	switch s[0] {
	case '{':
		return KindObject
	case '[':
		return KindArray
	case '"':
		return KindString
	case 'n':
		return literalKind(s, "null", KindNull)
	case 't':
		return literalKind(s, "true", KindBool)
	case 'f':
		return literalKind(s, "false", KindBool)
	case '-':
		return KindNumber
	default:
		if s[0] >= '0' && s[0] <= '9' {
			return KindNumber
		}
		return KindInvalid
	}
}

func literalKind(s []byte, want string, k Kind) Kind {
	if string(s) == want {
		return k
	}
	return KindInvalid
}

func objectOf(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	s := trimJSONSpace(raw)
	if len(s) == 0 || s[0] != '{' {
		return nil, false
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(s, &m); err != nil {
		return nil, false
	}
	return m, true
}

func objectField(raw json.RawMessage, key string) (json.RawMessage, bool) {
	m, ok := objectOf(raw)
	if !ok {
		return nil, false
	}
	v, ok := m[key]
	return v, ok
}

func objectFieldFold(raw json.RawMessage, key string) (json.RawMessage, bool) {
	m, ok := objectOf(raw)
	if !ok {
		return nil, false
	}
	if v, ok := m[key]; ok { // an exact match wins, and costs nothing
		return v, true
	}
	want := foldKey(key)
	var found json.RawMessage
	n := 0
	for k, v := range m {
		if foldKey(k) == want {
			found, n = v, n+1
		}
	}
	if n != 1 {
		return nil, false
	}
	return found, true
}

// foldKey normalises a field name the way Bitrix24 varies it: ASCII case and
// underscores. It deliberately does nothing more — a normaliser that also
// dropped digits or dashes would start matching genuinely different fields.
func foldKey(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' {
			continue
		}
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b = append(b, c)
	}
	return string(b)
}
