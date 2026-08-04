package phpq

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"reflect"
	"strconv"
	"strings"
)

// Encode renders m as a PHP-bracket query string:
//
//	fields[PHONE][0][VALUE]=112233&filter[>ID]=5
//
// # It encodes exactly once
//
// The batch server runs parse_url() on the cmd value and then parse_str() on the
// query, and parse_str URL-DECODES. So the nested query string must be encoded
// once — no more, and no less. There is no outer layer to compensate for, because
// the SDK sends batch as a JSON body: the notorious %26 -> %2526 double-encode is
// an artifact of CRest's form-urlencoded transport, not a property of batch.
//
// # Structural brackets stay raw; segments and values are escaped
//
// parse_str accepts either spelling of the brackets, so the choice is ours. Raw
// structural brackets keep the body readable in a log and in a test.
//
// Escaping the key SEGMENTS is not cosmetic, it is the reason the structure is
// trustworthy: a segment carrying a literal ']' or '&' — and segments are
// caller-supplied field names — would otherwise close a bracket or start a pair
// that the caller never wrote. Escaped, it cannot. This is why Encode owns the
// brackets and the caller never hands one in.
//
// url.QueryEscape does the escaping, which spells a space as '+'. parse_str reads
// '+' as a space. It also escapes '$' and '[' inside a VALUE, so a $result[a][B]
// placeholder ships percent-encoded — which is safe, and is what CRest itself
// does through http_build_query: the server runs parse_str BEFORE the placeholder
// regex, so the placeholder is decoded back to $result[a][B] before anything
// looks for it.
//
// Escaping protects every character in a segment except one class: a literal '['
// or ']' is UNREPRESENTABLE, because parse_str decodes the key before it splits
// it, undoing the escape before the structure is read. Encode returns
// ErrUnrepresentableKey rather than emit a key the server would silently read as
// a different key. Values are unaffected — parse_str parses brackets only in keys
// — so a bracket in a value ships fine.
//
// # Determinism
//
// Map keys are emitted sorted and slice elements in index order, at every level.
// Params is a Go map, so without sorting the same call would produce a different
// body on every run and no test could pin one.
//
// # Scalars
//
//	string                 verbatim
//	bool                   "1" / "0"   — http_build_query's rendering. NEVER "true"
//	                                     or "false": PHP reads the non-empty string
//	                                     "false" as TRUE
//	int/uint kinds         base 10
//	float32/float64        'f', shortest round-trip — never 1e+06, which the
//	                       server would read as the string "1e+06"
//	nil                    "" — emitted as k=, not dropped. Dropping is how a
//	                       "clear this field" turns into a no-op
//	[]byte, json.RawMessage
//	                       the bytes, as a string
//
// An empty map or slice emits nothing at all, because a query string has no
// spelling for one. A struct is an error: convert it with b24.ParamsOf, which
// round-trips through encoding/json.
func Encode(m map[string]any) (string, error) {
	var b strings.Builder
	for _, k := range mapKeysAny(m) {
		esc, err := escapeSegment(k)
		if err != nil {
			return "", err
		}
		if err := encodeValue(&b, esc, k, m[k], 1); err != nil {
			return "", err
		}
	}
	return b.String(), nil
}

// escapeSegment escapes one key segment, or refuses it.
//
// It is the single gate for ErrUnrepresentableKey: every key this package writes
// passes through here, so "no key we emit can be misread by parse_str" is a
// property of one function rather than a convention spread over the encoder.
func escapeSegment(seg string) (string, error) {
	if strings.ContainsAny(seg, "[]") {
		return "", fmt.Errorf("%w: %s", ErrUnrepresentableKey, clipKey(seg))
	}
	return url.QueryEscape(seg), nil
}

// encodeValue appends the pairs for v under prefix, which is already escaped.
// path is the unescaped key path, used only in error messages.
func encodeValue(b *strings.Builder, prefix, path string, v any, depth int) error {
	if depth > MaxEncodeDepth {
		return fmt.Errorf("%w: %s nests over %d levels (cycle?)", ErrTooDeep, clipKey(path), MaxEncodeDepth)
	}

	// Containers whose concrete type we know: the common shapes, without reflect.
	switch t := v.(type) {
	case Node:
		return encodeNode(b, prefix, path, t, depth)
	case map[string]any:
		return encodeMap(b, prefix, path, mapKeysAny(t), func(k string) any { return t[k] }, depth)
	case map[string]string:
		return encodeMap(b, prefix, path, mapKeysString(t), func(k string) any { return t[k] }, depth)
	case []any:
		return encodeList(b, prefix, path, len(t), func(i int) any { return t[i] }, depth)
	case []string:
		return encodeList(b, prefix, path, len(t), func(i int) any { return t[i] }, depth)
	}

	// Scalars.
	if s, ok, err := formatScalar(v); err != nil {
		return fmt.Errorf("%w (at %s)", err, clipKey(path))
	} else if ok {
		writePair(b, prefix, s)
		return nil
	}

	// Everything else: named types, other map and slice types, pointers.
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface:
		if rv.IsNil() {
			writePair(b, prefix, "")
			return nil
		}
		// Dereferencing is not nesting: depth is unchanged.
		return encodeValue(b, prefix, path, rv.Elem().Interface(), depth)

	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return fmt.Errorf("%w: map keyed by %s (at %s)", ErrUnsupportedType, rv.Type().Key(), clipKey(path))
		}
		kt := rv.Type().Key()
		return encodeMap(b, prefix, path, reflectMapKeys(rv), func(k string) any {
			return rv.MapIndex(reflect.ValueOf(k).Convert(kt)).Interface()
		}, depth)

	case reflect.Slice, reflect.Array:
		// A named []byte — json.RawMessage's siblings — is bytes, not a list.
		if isByteSlice(rv) {
			writePair(b, prefix, string(rv.Bytes()))
			return nil
		}
		return encodeList(b, prefix, path, rv.Len(), func(i int) any { return rv.Index(i).Interface() }, depth)
	}

	// Named scalar types: type Status string, type Amount float64.
	if s, ok, err := reflectScalar(rv); err != nil {
		return fmt.Errorf("%w (at %s)", err, clipKey(path))
	} else if ok {
		writePair(b, prefix, s)
		return nil
	}

	return fmt.Errorf("%w: %T (at %s) — convert it with b24.ParamsOf", ErrUnsupportedType, v, clipKey(path))
}

func encodeMap(b *strings.Builder, prefix, path string, keys []string, get func(string) any, depth int) error {
	for _, k := range keys {
		esc, err := escapeSegment(k)
		if err != nil {
			return fmt.Errorf("%w (at %s)", err, clipKey(path))
		}
		if err := encodeValue(b, prefix+"["+esc+"]", path+"["+k+"]", get(k), depth+1); err != nil {
			return err
		}
	}
	return nil
}

func encodeList(b *strings.Builder, prefix, path string, count int, get func(int) any, depth int) error {
	for i := 0; i < count; i++ {
		idx := strconv.Itoa(i)
		// http_build_query emits explicit indices — select[0]=ID&select[1]=TITLE
		// — and so do we. The index needs no escaping; it is digits.
		if err := encodeValue(b, prefix+"["+idx+"]", path+"["+idx+"]", get(i), depth+1); err != nil {
			return err
		}
	}
	return nil
}

// encodeNode renders a decoded tree back onto the wire, so that Decode and Encode
// compose. A KindList becomes explicit indices, matching the rest of Encode.
func encodeNode(b *strings.Builder, prefix, path string, v Node, depth int) error {
	if depth > MaxEncodeDepth {
		return fmt.Errorf("%w: %s nests over %d levels", ErrTooDeep, clipKey(path), MaxEncodeDepth)
	}
	switch v.Kind() {
	case KindAbsent:
		return nil
	case KindString:
		s, _ := v.Str()
		writePair(b, prefix, s)
		return nil
	case KindList:
		elems, _ := v.List()
		return encodeList(b, prefix, path, len(elems), func(i int) any { return elems[i] }, depth)
	case KindMap:
		keys := v.Keys()
		return encodeMap(b, prefix, path, keys, func(k string) any {
			c, _ := v.Child(k)
			return c
		}, depth)
	}
	return fmt.Errorf("%w: %s (at %s)", ErrUnsupportedType, v.Kind(), clipKey(path))
}

// writePair appends "prefix=escape(val)", with a separator if anything precedes
// it. prefix is already escaped; val is escaped here. This is the ONLY place a
// pair is written, so "encoded exactly once" is checkable by reading one function.
func writePair(b *strings.Builder, prefix, val string) {
	if b.Len() > 0 {
		b.WriteByte('&')
	}
	b.WriteString(prefix)
	b.WriteByte('=')
	b.WriteString(url.QueryEscape(val))
}

// isByteSlice reports whether rv is a []byte under some name. Such a value is
// bytes, not a list of numbers: json.RawMessage is the case that matters, and a
// user's `type Blob []byte` must not encode as blob[0]=120&blob[1]=121.
func isByteSlice(rv reflect.Value) bool {
	return rv.Kind() == reflect.Slice && rv.Type().Elem().Kind() == reflect.Uint8
}

// reflectScalar renders a scalar whose concrete type formatScalar cannot name:
// `type Status string`, `type Amount float64`, and anything else a caller defines
// and drops into Params.
//
// It exists so that Encode and NewNode share ONE notion of how a scalar is
// spelled. They had two, briefly, and they disagreed: a named string encoded and
// failed to build a tree.
func reflectScalar(rv reflect.Value) (string, bool, error) {
	switch rv.Kind() {
	case reflect.String:
		return rv.String(), true, nil
	case reflect.Bool:
		return formatBool(rv.Bool()), true, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(rv.Int(), 10), true, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(rv.Uint(), 10), true, nil
	case reflect.Float32:
		return formatFloat(rv.Float(), 32)
	case reflect.Float64:
		return formatFloat(rv.Float(), 64)
	}
	return "", false, nil
}

func formatFloat(f float64, bits int) (string, bool, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "", true, ErrNonFiniteFloat
	}
	// 'f' with -1 precision: shortest round-trip, never scientific. 1e+06 would
	// reach the server as the literal string "1e+06".
	return strconv.FormatFloat(f, 'f', -1, bits), true, nil
}

func formatBool(v bool) string {
	// "1"/"0", never "true"/"false". The server evaluates raw PHP truthiness, and
	// the non-empty string "false" is TRUE — silently inverting the intent.
	if v {
		return "1"
	}
	return "0"
}

// formatScalar renders v if v is a scalar this wire can carry.
//
// ok is false when v is not a scalar at all, which is the caller's signal to try
// the container paths; err is non-nil only when v IS a scalar and is unshippable.
func formatScalar(v any) (s string, ok bool, err error) {
	switch t := v.(type) {
	case nil:
		return "", true, nil
	case string:
		return t, true, nil
	case bool:
		return formatBool(t), true, nil
	case int:
		return strconv.FormatInt(int64(t), 10), true, nil
	case int8:
		return strconv.FormatInt(int64(t), 10), true, nil
	case int16:
		return strconv.FormatInt(int64(t), 10), true, nil
	case int32:
		return strconv.FormatInt(int64(t), 10), true, nil
	case int64:
		return strconv.FormatInt(t, 10), true, nil
	case uint:
		return strconv.FormatUint(uint64(t), 10), true, nil
	case uint8:
		return strconv.FormatUint(uint64(t), 10), true, nil
	case uint16:
		return strconv.FormatUint(uint64(t), 10), true, nil
	case uint32:
		return strconv.FormatUint(uint64(t), 10), true, nil
	case uint64:
		return strconv.FormatUint(t, 10), true, nil
	case float32:
		return formatFloat(float64(t), 32)
	case float64:
		return formatFloat(t, 64)
	case json.RawMessage:
		return string(t), true, nil
	case []byte:
		return string(t), true, nil
	}
	return "", false, nil
}
