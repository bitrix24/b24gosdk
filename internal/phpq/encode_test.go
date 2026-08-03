package phpq

import (
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strings"
	"testing"
)

func TestEncode(t *testing.T) {
	tests := []struct {
		name string
		in   map[string]any
		want string
	}{
		{"empty", map[string]any{}, ""},
		{"nil map", nil, ""},
		{"flat string", map[string]any{"ID": "7405"}, "ID=7405"},

		{
			"nested map",
			map[string]any{"filter": map[string]any{"ASSIGNED_BY_ID": "1"}},
			"filter[ASSIGNED_BY_ID]=1",
		},
		{
			// The shape §7.2 says url.Values cannot express.
			"deep mixed nesting",
			map[string]any{"fields": map[string]any{
				"PHONE": []any{map[string]any{"VALUE": "112233"}},
			}},
			"fields[PHONE][0][VALUE]=112233",
		},
		{
			// http_build_query emits explicit indices, not select[].
			"slice gets explicit indices",
			map[string]any{"select": []string{"ID", "TITLE"}},
			"select[0]=ID&select[1]=TITLE",
		},

		{"bool true is 1", map[string]any{"a": true}, "a=1"},
		{"bool false is 0", map[string]any{"a": false}, "a=0"},
		{"int", map[string]any{"a": 5}, "a=5"},
		{"negative int", map[string]any{"a": -5}, "a=-5"},
		{"int64", map[string]any{"a": int64(9007199254740993)}, "a=9007199254740993"},
		{"uint", map[string]any{"a": uint(7)}, "a=7"},
		{"float", map[string]any{"a": 1.5}, "a=1.5"},
		{"float32", map[string]any{"a": float32(1.5)}, "a=1.5"},
		{
			// 1e+06 would arrive at the server as the string "1e+06".
			"large float is not scientific",
			map[string]any{"a": 1000000.0},
			"a=1000000",
		},
		{"nil value is empty, not dropped", map[string]any{"a": nil}, "a="},
		{"empty string", map[string]any{"a": ""}, "a="},
		{"bytes", map[string]any{"a": []byte("xy")}, "a=xy"},
		{
			"json.RawMessage rides as its bytes",
			map[string]any{"a": json.RawMessage(`{"k":1}`)},
			"a=%7B%22k%22%3A1%7D",
		},

		{"empty slice emits nothing", map[string]any{"a": []string{}}, ""},
		{"empty map emits nothing", map[string]any{"a": map[string]any{}}, ""},
		{"nil slice emits nothing", map[string]any{"a": []string(nil)}, ""},

		{"space becomes plus", map[string]any{"a": "x y"}, "a=x+y"},
		{"ampersand in value is escaped", map[string]any{"a": "x&b=2"}, "a=x%26b%3D2"},
		{"utf-8 value", map[string]any{"a": "Ы"}, "a=%D0%AB"},

		{
			// Keys pass through verbatim: event.* takes lowercase `handler`
			// while placement.* takes uppercase HANDLER.
			"keys are not case-normalised",
			map[string]any{"handler": "a", "HANDLER": "b"},
			"HANDLER=b&handler=a",
		},
		{
			"map[string]string",
			map[string]any{"m": map[string]string{"b": "2", "a": "1"}},
			"m[a]=1&m[b]=2",
		},
		{
			"[]any of mixed scalars",
			map[string]any{"a": []any{1, "x", true, nil}},
			"a[0]=1&a[1]=x&a[2]=1&a[3]=",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Encode(tc.in)
			if err != nil {
				t.Fatalf("Encode: unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("Encode\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}

// TestEncodeStructuralBracketsStayRaw pins the §7.2 rule: the brackets that carry
// the STRUCTURE are literal, so the body is readable; everything the caller
// supplied is escaped.
func TestEncodeStructuralBracketsStayRaw(t *testing.T) {
	got, err := Encode(map[string]any{"fields": map[string]any{"PHONE": []any{"1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "fields[PHONE][0]=") {
		t.Errorf("structural brackets should be raw, got %q", got)
	}
	if strings.Contains(got, "%5B") || strings.Contains(got, "%5D") {
		t.Errorf("structural brackets should not be percent-encoded, got %q", got)
	}
}

// TestEncodeEscapesSegments is the structural half of the encoder's guarantee.
//
// Key segments are caller-supplied field names. If a segment carrying '&' were
// emitted raw it would open a pair the caller never wrote — one map key would
// silently become two top-level params. Escaping is what makes that
// unrepresentable, so it gets a test that asserts the injected text cannot be
// read back as structure.
//
// This works because parse_str — and Decode, which matches it — splits on '&' and
// '=' BEFORE percent-decoding, so an escaped separator is invisible to the split.
// Brackets are the exception and are covered by TestEncodeRefusesBracketsInKeys.
func TestEncodeEscapesSegments(t *testing.T) {
	tests := []struct {
		name    string
		segment string
	}{
		{"pair separator", "x&evil"},
		{"assignment", "x=1"},
		{"full injection minus brackets", "x=1&evil"},
		{"percent", "x%5D"},
		{"plus", "x+y"},
		{"space", "x y"},
		{"newline", "x\ny"},
		{"unicode", "Ключ"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			q, err := Encode(map[string]any{"filter": map[string]any{tc.segment: "v"}})
			if err != nil {
				t.Fatal(err)
			}

			// Exactly one pair: the injection did not become structure.
			if n := strings.Count(q, "&"); n != 0 {
				t.Errorf("segment %q produced %d extra pairs: %q", tc.segment, n, q)
			}

			// And it survives one URL-decode — what parse_str does — byte for
			// byte, with the segment intact inside the structural brackets.
			got, err := url.QueryUnescape(q)
			if err != nil {
				t.Fatalf("QueryUnescape(%q): %v", q, err)
			}
			want := "filter[" + tc.segment + "]=v"
			if got != want {
				t.Errorf("segment %q decoded to %q, want %q (wire %q)",
					tc.segment, got, want, q)
			}
		})
	}
}

// TestEncodeRefusesBracketsInKeys pins the one thing escaping cannot fix.
//
// parse_str percent-decodes a key BEFORE splitting it on brackets, so an escaped
// bracket is un-escaped before the structure is read: filter[x%5D]=v reaches the
// server as filter[x]], which parse_str reads as filter['x'] — the stray bracket
// silently discarded, the value landing under a key the caller never asked for.
// The format has no escape mechanism for this. Emitting the key anyway would be
// returning a wrong string; Encode returns the error instead.
func TestEncodeRefusesBracketsInKeys(t *testing.T) {
	tests := []struct {
		name string
		in   map[string]any
	}{
		{"closing bracket, top level", map[string]any{"x]": "v"}},
		{"opening bracket, top level", map[string]any{"x[": "v"}},
		{"nested segment", map[string]any{"filter": map[string]any{"x]": "v"}}},
		{"structure injection", map[string]any{"filter": map[string]any{"x]=1&evil[y": "v"}}},
		{"deep segment", map[string]any{"a": map[string]any{"b": map[string]any{"c]": "v"}}}},
		{"map[string]string segment", map[string]any{"m": map[string]string{"c[": "v"}}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			q, err := Encode(tc.in)
			if !errors.Is(err, ErrUnrepresentableKey) {
				t.Fatalf("Encode = %q, %v; want ErrUnrepresentableKey", q, err)
			}
			if q != "" {
				t.Errorf("a refused Encode still produced %q", q)
			}
		})
	}
}

// TestEncodeAllowsBracketsInValues: the same character is fine on the value side,
// because parse_str parses brackets only in keys. This is what lets a $result
// chain ship at all.
func TestEncodeAllowsBracketsInValues(t *testing.T) {
	q, err := Encode(map[string]any{"filter": map[string]any{"ID": "$result[a][B]"}})
	if err != nil {
		t.Fatalf("a bracket in a value was refused: %v", err)
	}
	got, err := url.QueryUnescape(q)
	if err != nil {
		t.Fatal(err)
	}
	if got != "filter[ID]=$result[a][B]" {
		t.Errorf("value decoded to %q", got)
	}
}

// TestEncodeEscapesValues is the same guarantee on the value side.
func TestEncodeEscapesValues(t *testing.T) {
	values := []string{
		"plain",
		"a&b=c",
		"100%",
		"x+y",
		"x y",
		"$result[get_user][ID]",
		"]]][[[",
		"",
		"Ы",
	}

	for _, v := range values {
		q, err := Encode(map[string]any{"k": v})
		if err != nil {
			t.Fatalf("Encode(%q): %v", v, err)
		}
		if strings.Count(q, "&") != 0 {
			t.Errorf("value %q leaked a separator: %q", v, q)
		}
		// One URL-decode — what parse_str does on the server — must recover the
		// value byte for byte.
		raw, ok := strings.CutPrefix(q, "k=")
		if !ok {
			t.Fatalf("Encode(%q) = %q, want it to start with k=", v, q)
		}
		got, err := url.QueryUnescape(raw)
		if err != nil {
			t.Fatalf("QueryUnescape(%q) after Encode(%q): %v", raw, v, err)
		}
		if got != v {
			t.Errorf("value %q round-tripped to %q via %q", v, got, q)
		}
	}
}

// TestEncodeIsDeterministic: Params is a Go map, so without sorting the same call
// would produce a different body every run and no test could pin one.
func TestEncodeIsDeterministic(t *testing.T) {
	in := map[string]any{
		"z": "1", "a": "2", "m": map[string]any{"q": "3", "b": "4", "c": "5"},
		"k": "6", "f": "7", "j": "8",
	}
	first, err := Encode(in)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		got, err := Encode(in)
		if err != nil {
			t.Fatal(err)
		}
		if got != first {
			t.Fatalf("Encode is not deterministic:\n %q\n %q", first, got)
		}
	}
	want := "a=2&f=7&j=8&k=6&m[b]=4&m[c]=5&m[q]=3&z=1"
	if first != want {
		t.Errorf("Encode\n got %q\nwant %q", first, want)
	}
}

// TestEncodeEncodesExactlyOnce: parse_str URL-decodes once, so the nested query
// must be encoded once. Double-encoding is the %26 -> %2526 bug.
func TestEncodeEncodesExactlyOnce(t *testing.T) {
	q, err := Encode(map[string]any{"a": "x&y"})
	if err != nil {
		t.Fatal(err)
	}
	if q != "a=x%26y" {
		t.Fatalf("Encode = %q, want %q (%%2526 means it encoded twice)", q, "a=x%26y")
	}
	// One decode — what the server does — must recover the original.
	got, err := url.QueryUnescape("x%26y")
	if err != nil {
		t.Fatal(err)
	}
	if got != "x&y" {
		t.Errorf("one decode gave %q, want %q", got, "x&y")
	}
}

// TestEncodeRefPlaceholder: a $result chain ships percent-encoded, and that is
// fine — the server runs parse_str before the placeholder regex, so the
// placeholder is decoded back before anything looks for it.
func TestEncodeRefPlaceholder(t *testing.T) {
	q, err := Encode(map[string]any{
		"filter": map[string]any{"ASSIGNED_BY_ID": "$result[get_user][ID]"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The placeholder ships percent-encoded; the server decodes it back before
	// the substitution regex runs. What matters here is that it survives as ONE
	// value and is not split or mangled by the encoder.
	const want = "filter[ASSIGNED_BY_ID]=%24result%5Bget_user%5D%5BID%5D"
	if q != want {
		t.Errorf("placeholder encoded as %q, want %q", q, want)
	}
	if unescaped, err := url.QueryUnescape(q); err != nil {
		t.Fatal(err)
	} else if unescaped != "filter[ASSIGNED_BY_ID]=$result[get_user][ID]" {
		t.Errorf("decodes back to %q", unescaped)
	}
}

// TestEncodeCycle: EncodeQuery takes the caller's Params directly, and a
// self-referential map is constructible in Go. The cap is what stands between
// that and a stack overflow inside the SDK.
func TestEncodeCycle(t *testing.T) {
	m := map[string]any{}
	m["self"] = m

	_, err := Encode(m)
	if !errors.Is(err, ErrTooDeep) {
		t.Fatalf("Encode(cyclic) error = %v, want ErrTooDeep", err)
	}
}

func TestEncodeDepthLimit(t *testing.T) {
	// Exactly at the cap: fine.
	atCap := nestTo(MaxEncodeDepth)
	if _, err := Encode(atCap); err != nil {
		t.Errorf("Encode at depth %d: unexpected error %v", MaxEncodeDepth, err)
	}
	// One past: refused.
	over := nestTo(MaxEncodeDepth + 1)
	if _, err := Encode(over); !errors.Is(err, ErrTooDeep) {
		t.Errorf("Encode at depth %d: error = %v, want ErrTooDeep", MaxEncodeDepth+1, err)
	}
}

func nestTo(depth int) map[string]any {
	leaf := any("v")
	for i := 0; i < depth-1; i++ {
		leaf = map[string]any{"a": leaf}
	}
	return map[string]any{"a": leaf}
}

func TestEncodeErrors(t *testing.T) {
	type unsupported struct{ A int }

	tests := []struct {
		name string
		in   map[string]any
		want error
	}{
		{"struct", map[string]any{"a": unsupported{1}}, ErrUnsupportedType},
		{"chan", map[string]any{"a": make(chan int)}, ErrUnsupportedType},
		{"func", map[string]any{"a": func() {}}, ErrUnsupportedType},
		{"complex", map[string]any{"a": complex(1, 2)}, ErrUnsupportedType},
		{"map keyed by int", map[string]any{"a": map[int]string{1: "x"}}, ErrUnsupportedType},
		{"NaN", map[string]any{"a": math.NaN()}, ErrNonFiniteFloat},
		{"+Inf", map[string]any{"a": math.Inf(1)}, ErrNonFiniteFloat},
		{"-Inf", map[string]any{"a": math.Inf(-1)}, ErrNonFiniteFloat},
		{"NaN float32", map[string]any{"a": float32(math.NaN())}, ErrNonFiniteFloat},
		{"nested struct", map[string]any{"a": map[string]any{"b": unsupported{1}}}, ErrUnsupportedType},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Encode(tc.in)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Encode error = %v, want %v", err, tc.want)
			}
		})
	}
}

// TestEncodeNamedTypes: a user's `type Status string` or `type IDs []int` must
// encode, because Params is map[string]any and those land in it constantly.
func TestEncodeNamedTypes(t *testing.T) {
	type Status string
	type IDs []int
	type Blob []byte
	type Fields map[string]string

	n := 7
	tests := []struct {
		name string
		in   map[string]any
		want string
	}{
		{"named string", map[string]any{"a": Status("NEW")}, "a=NEW"},
		{"named slice", map[string]any{"a": IDs{1, 2}}, "a[0]=1&a[1]=2"},
		{"named bytes is a string", map[string]any{"a": Blob("xy")}, "a=xy"},
		{"named map", map[string]any{"a": Fields{"K": "V"}}, "a[K]=V"},
		{"pointer is dereferenced", map[string]any{"a": &n}, "a=7"},
		{"nil pointer is empty", map[string]any{"a": (*int)(nil)}, "a="},
		{"array", map[string]any{"a": [2]string{"x", "y"}}, "a[0]=x&a[1]=y"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Encode(tc.in)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			if got != tc.want {
				t.Errorf("Encode\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}

// TestEncodeScalarMatrix walks every scalar width, both directly and behind a
// named type, because Params is map[string]any and any of them can land in it.
// The two paths are separate code (a type switch and a reflect fallback) and must
// not disagree about how a number is spelled.
func TestEncodeScalarMatrix(t *testing.T) {
	type (
		nInt     int8
		nUint    uint16
		nFloat32 float32
		nFloat64 float64
		nBool    bool
	)

	tests := []struct {
		name string
		v    any
		want string
	}{
		{"int8", int8(-8), "a=-8"},
		{"int16", int16(-16), "a=-16"},
		{"int32", int32(-32), "a=-32"},
		{"int64 min", int64(math.MinInt64), "a=-9223372036854775808"},
		{"uint8", uint8(8), "a=8"},
		{"uint16", uint16(16), "a=16"},
		{"uint32", uint32(32), "a=32"},
		{"uint64 max", uint64(math.MaxUint64), "a=18446744073709551615"},
		{"float32 fraction", float32(0.25), "a=0.25"},
		{"float64 tiny", 0.000001, "a=0.000001"},
		{"float64 negative", -2.5, "a=-2.5"},

		{"named int8", nInt(-8), "a=-8"},
		{"named uint16", nUint(16), "a=16"},
		{"named float32", nFloat32(0.25), "a=0.25"},
		{"named float64", nFloat64(1000000), "a=1000000"},
		{"named bool true", nBool(true), "a=1"},
		{"named bool false", nBool(false), "a=0"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Encode(map[string]any{"a": tc.v})
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			if got != tc.want {
				t.Errorf("Encode(%T %v)\n got %q\nwant %q", tc.v, tc.v, got, tc.want)
			}
		})
	}
}

// TestEncodeNamedNonFiniteFloat: the reflect path must refuse a NaN too, or the
// guarantee holds only for the types the type switch happens to name.
func TestEncodeNamedNonFiniteFloat(t *testing.T) {
	type nFloat64 float64
	type nFloat32 float32

	for _, v := range []any{nFloat64(math.NaN()), nFloat64(math.Inf(1)), nFloat32(math.Inf(-1))} {
		if _, err := Encode(map[string]any{"a": v}); !errors.Is(err, ErrNonFiniteFloat) {
			t.Errorf("Encode(%T): error = %v, want ErrNonFiniteFloat", v, err)
		}
	}
}

// TestEncodeErrorsCarryNoValues: the encoder's errors name the key path and the
// TYPE, never the value. A Params value on this SDK's hot path is a business
// field and, on the auth path, a token.
func TestEncodeErrorsCarryNoValues(t *testing.T) {
	type secretish struct{ Token string }

	_, err := Encode(map[string]any{
		"auth": map[string]any{"access_token": secretish{Token: "s6p6eclrvim6da22ft9ch94ekreb52lv"}},
	})
	if err == nil {
		t.Fatal("want an error")
	}
	if strings.Contains(err.Error(), "s6p6eclrvim6da22ft9ch94ekreb52lv") {
		t.Fatalf("error leaked a value: %v", err)
	}
	// The key path is what makes it diagnosable, so it should be there.
	if !strings.Contains(err.Error(), "access_token") {
		t.Errorf("error should name the key path, got: %v", err)
	}
}

// TestEncodeDoesNotMutate: INV-PARAMS — the SDK writes only into maps it
// allocated. Encode allocates nothing of the caller's and must leave the input
// byte-identical.
func TestEncodeDoesNotMutate(t *testing.T) {
	inner := map[string]any{"b": "2"}
	list := []any{"x"}
	in := map[string]any{"a": inner, "l": list}

	if _, err := Encode(in); err != nil {
		t.Fatal(err)
	}

	if len(in) != 2 {
		t.Errorf("Encode changed the input map size to %d", len(in))
	}
	if len(inner) != 1 || inner["b"] != "2" {
		t.Errorf("Encode wrote into a nested map: %v", inner)
	}
	if len(list) != 1 || list[0] != "x" {
		t.Errorf("Encode wrote into a nested slice: %v", list)
	}
}

func mustNode(t *testing.T, n Node, path ...string) Node {
	t.Helper()
	c, ok := n.Lookup(path...)
	if !ok {
		t.Fatalf("no node at %v", path)
	}
	return c
}
