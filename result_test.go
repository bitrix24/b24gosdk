package b24gosdk

import (
	"encoding/json"
	"errors"
	"testing"
)

// Bitrix24 answers with a number in one family and a quoted number in another,
// inside one workflow: disk.* gives 6687, tasks.* gives "3711". Both must land
// in the same field without a hand-written UnmarshalJSON.
func TestIDAcceptsBothWireShapes(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want ID
	}{
		{"json number", `6687`, 6687},
		{"quoted number", `"3711"`, 3711},
		{"null is unset", `null`, 0},
		{"empty string is unset", `""`, 0},
		{"zero", `0`, 0},
		{"negative", `-5`, -5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got ID
			if err := json.Unmarshal([]byte(tc.in), &got); err != nil {
				t.Fatalf("Unmarshal(%s): %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("Unmarshal(%s) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}
}

// A changed API must not hide behind a plausible zero.
func TestIDRejectsNonInteger(t *testing.T) {
	for _, in := range []string{`{}`, `[]`, `"abc"`, `true`, `1.5`} {
		var got ID
		if err := json.Unmarshal([]byte(in), &got); err == nil {
			t.Errorf("Unmarshal(%s) = %d, want an error", in, got)
		}
	}
}

// Both real uses: a struct field, and a result that IS the identifier.
func TestIDInStructAndAsBareResult(t *testing.T) {
	var disk struct {
		ID ID `json:"ID"`
	}
	if err := json.Unmarshal([]byte(`{"ID": 6687}`), &disk); err != nil {
		t.Fatal(err)
	}
	var task struct {
		ID ID `json:"id"`
	}
	if err := json.Unmarshal([]byte(`{"id": "3711"}`), &task); err != nil {
		t.Fatal(err)
	}
	var bare ID
	if err := json.Unmarshal([]byte(`42`), &bare); err != nil {
		t.Fatal(err)
	}
	if disk.ID != 6687 || task.ID != 3711 || bare != 42 {
		t.Fatalf("disk=%d task=%d bare=%d", disk.ID, task.ID, bare)
	}
}

func TestIDRoundTrips(t *testing.T) {
	b, err := json.Marshal(ID(42))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "42" {
		t.Errorf("Marshal(ID(42)) = %s, want 42", b)
	}
	if got := ID(42).String(); got != "42" {
		t.Errorf("String() = %q", got)
	}
	if !ID(0).IsZero() || ID(1).IsZero() {
		t.Error("IsZero is wrong")
	}
}

// The single-key wrapper that cost five of twelve tutorials a throwaway struct.
func TestUnwrap(t *testing.T) {
	raw := json.RawMessage(`{"task":{"id":"3711","title":"Ship it"}}`)

	inner, ok := Unwrap(raw, "task")
	if !ok {
		t.Fatal("Unwrap(task) not found")
	}
	var got struct {
		ID    ID     `json:"id"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(inner, &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != 3711 || got.Title != "Ship it" {
		t.Fatalf("got %+v", got)
	}

	// Several keys walk deeper.
	if v, ok := Unwrap(json.RawMessage(`{"task":{"creator":{"id":7}}}`), "task", "creator", "id"); !ok || string(v) != "7" {
		t.Errorf("nested Unwrap = %s, %v", v, ok)
	}
	// Zero keys return the input unchanged.
	if v, ok := Unwrap(raw); !ok || string(v) != string(raw) {
		t.Errorf("Unwrap() = %s, %v", v, ok)
	}
	// A miss is reported, never guessed at.
	if _, ok := Unwrap(raw, "TYPO"); ok {
		t.Error("Unwrap(TYPO) reported found")
	}
	// Matching is exact: a rename must be a visible miss, not a silent nil.
	if _, ok := Unwrap(json.RawMessage(`{"ufTaskWebdavFiles":[]}`), "UF_TASK_WEBDAV_FILES"); ok {
		t.Error("Unwrap matched a differently-spelled key; it must be exact")
	}
	// Walking into a non-object is a miss, not a panic.
	if _, ok := Unwrap(json.RawMessage(`[1,2,3]`), "x"); ok {
		t.Error("Unwrap on an array reported found")
	}
}

// The rename that made a tutorial write its own normalising lookup.
func TestUnwrapFold(t *testing.T) {
	raw := json.RawMessage(`{"ufTaskWebdavFiles":[1,2],"id":7}`)

	if v, ok := UnwrapFold(raw, "UF_TASK_WEBDAV_FILES"); !ok || string(v) != "[1,2]" {
		t.Errorf("UnwrapFold = %s, %v", v, ok)
	}
	// An exact key still works.
	if v, ok := UnwrapFold(raw, "id"); !ok || string(v) != "7" {
		t.Errorf("UnwrapFold(id) = %s, %v", v, ok)
	}
	// An ambiguous normalisation reports NOT FOUND rather than guessing.
	if _, ok := UnwrapFold(json.RawMessage(`{"a_b":1,"ab":2}`), "AB"); ok {
		t.Error("UnwrapFold resolved an ambiguous match")
	}
	if _, ok := UnwrapFold(raw, "nope"); ok {
		t.Error("UnwrapFold(nope) reported found")
	}
}

func TestKeys(t *testing.T) {
	keys, ok := Keys(json.RawMessage(`{"ufTaskWebdavFiles":[],"id":1}`))
	if !ok || len(keys) != 2 {
		t.Fatalf("Keys = %v, %v", keys, ok)
	}
	if _, ok := Keys(json.RawMessage(`[1]`)); ok {
		t.Error("Keys on an array reported ok")
	}
}

// An empty user field arrives as null, "", false, [] or {} depending on the
// method and the field's type. One predicate must cover all five.
func TestIsEmpty(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want bool
	}{
		{``, true},         // no value at all
		{`null`, true},     // unset user field
		{`""`, true},       // unset string field
		{`false`, true},    // unset boolean-ish field
		{`[]`, true},       // empty collection
		{`{}`, true},       // empty object
		{`[ ]`, true},      // whitespace inside
		{`0`, false},       // a numeric zero is a VALUE
		{`"x"`, false},     // a real string
		{`true`, false},    // a real true
		{`[1]`, false},     // a real collection
		{`{"a":1}`, false}, // a real object
	} {
		if got := IsEmpty(json.RawMessage(tc.in)); got != tc.want {
			t.Errorf("IsEmpty(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

// The three crm_multifield operations must be distinguishable at the call site,
// because the wire format does not announce which one a row is.
func TestMultifieldOperations(t *testing.T) {
	add := MultifieldAdd("+7 900 000-00-00", "MOBILE")
	if _, hasID := add["ID"]; hasID {
		t.Error("MultifieldAdd emitted an ID; a row with an ID updates instead of adding")
	}
	if add["VALUE"] != "+7 900 000-00-00" || add["VALUE_TYPE"] != "MOBILE" {
		t.Errorf("MultifieldAdd = %v", add)
	}
	// An empty type lets the portal pick its default rather than sending "".
	if _, has := MultifieldAdd("+7 900 000-00-00", "")["VALUE_TYPE"]; has {
		t.Error("MultifieldAdd sent an empty VALUE_TYPE")
	}

	set := MultifieldSet(55, "+7 900 111-11-11")
	if set["ID"] != ID(55) || set["VALUE"] != "+7 900 111-11-11" {
		t.Errorf("MultifieldSet = %v", set)
	}

	del := MultifieldDelete(55)
	if del["ID"] != ID(55) || del["DELETE"] != "Y" {
		t.Errorf("MultifieldDelete = %v", del)
	}
	if _, has := del["VALUE"]; has {
		t.Error("MultifieldDelete used the ambiguous empty-VALUE form")
	}
}

// A row built from a decoded ID must serialise as a plain number, the way the
// portal expects it — the round trip a real update performs.
func TestMultifieldSerialisesDecodedID(t *testing.T) {
	var row struct {
		ID ID `json:"ID"`
	}
	if err := json.Unmarshal([]byte(`{"ID":"55"}`), &row); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(map[string]any{
		"PHONE": []map[string]any{MultifieldDelete(row.ID)},
	})
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"PHONE":[{"DELETE":"Y","ID":55}]}`
	if string(b) != want {
		t.Errorf("marshalled = %s, want %s", b, want)
	}
}

// Kind must recognise every shape a Bitrix24 field is known to arrive in, and
// the reason each row is here is a real portal answer, not a JSON textbook.
//
// The pairs that matter: an object and an array for the SAME product property
// (single-value against multiple), which is the case that makes a fixed decode
// target wrong half the time; and the four spellings of "empty", which IsEmpty
// collapses into one answer and Kind must keep apart — a caller that got null
// has no value, a caller that got "" has a scalar the property was reclassified
// into.
func TestKindNamesTheShapesThePortalSends(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want Kind
	}{
		{"multiple property: array of values", `[{"value":"1","valueId":"7"}]`, KindArray},
		{"single-value property: one object", `{"value":"1","valueId":"7"}`, KindObject},
		{"list result wrapped in a key", `{"products":[]}`, KindObject},
		{"BoolEnum reclassification: bare scalar", `"N"`, KindString},
		{"unset field as null", `null`, KindNull},
		{"unset field as empty string", `""`, KindString},
		{"unset field as false", `false`, KindBool},
		{"unset collection as []", `[]`, KindArray},
		{"unset collection as {}", `{}`, KindObject},
		{"id as a number", `6687`, KindNumber},
		{"negative number", `-1`, KindNumber},
		{"float", `1.5`, KindNumber},
		{"true", `true`, KindBool},

		// Nothing at all, which is what an absent map entry hands over.
		{"no value", ``, KindInvalid},
		{"whitespace only", "  \n\t", KindInvalid},

		// A leading n/t/f is not enough: these must not pass as null or bool,
		// because the caller would then skip the field instead of reporting a
		// response it cannot read.
		{"not the null literal", `nul`, KindInvalid},
		{"not the true literal", `truthy`, KindInvalid},
		{"not the false literal", `false,`, KindInvalid},
		{"not JSON at all", `<html>`, KindInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Result(tc.in).Kind(); got != tc.want {
				t.Errorf("Kind(%s) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

// Leading and trailing whitespace comes with any pretty-printed body, and must
// not change the answer.
func TestKindIgnoresSurroundingWhitespace(t *testing.T) {
	if got := Result("  \n {\"a\":1}\t ").Kind(); got != KindObject {
		t.Errorf("Kind = %v, want %v", got, KindObject)
	}
}

// The point of Kind is choosing a decode target, so the test that matters is
// that the chosen target actually works on the value that produced it. This is
// the productProperty dispatch from the catalog tutorial, in miniature.
func TestKindDrivesTheDecodeItPromises(t *testing.T) {
	type value struct {
		Value string `json:"value"`
	}
	decode := func(raw json.RawMessage) ([]value, error) {
		switch Result(raw).Kind() {
		case KindArray:
			var vs []value
			return vs, json.Unmarshal(raw, &vs)
		case KindObject:
			var v value
			err := json.Unmarshal(raw, &v)
			return []value{v}, err
		case KindNull:
			return nil, nil
		default:
			return nil, errUnexpectedShape
		}
	}

	for _, tc := range []struct {
		name string
		in   string
		want int
	}{
		{"multiple", `[{"value":"a"},{"value":"b"}]`, 2},
		{"single", `{"value":"a"}`, 1},
		{"unset", `null`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decode(json.RawMessage(tc.in))
			if err != nil {
				t.Fatalf("decode(%s): %v", tc.in, err)
			}
			if len(got) != tc.want {
				t.Errorf("decoded %d values, want %d", len(got), tc.want)
			}
		})
	}

	if _, err := decode(json.RawMessage(`"N"`)); err == nil {
		t.Error("a reclassified scalar decoded as a value list; it must be reported")
	}
}

var errUnexpectedShape = errors.New("b24gosdk: unexpected shape")

// A Kind must print its name: it reaches the user through error messages built
// by the caller, and "unexpected shape 5" tells nobody anything.
func TestKindPrintsItsName(t *testing.T) {
	for k, want := range map[Kind]string{
		KindInvalid: "invalid",
		KindNull:    "null",
		KindBool:    "bool",
		KindNumber:  "number",
		KindString:  "string",
		KindArray:   "array",
		KindObject:  "object",
		Kind(200):   "invalid",
	} {
		if got := k.String(); got != want {
			t.Errorf("Kind(%d).String() = %q, want %q", uint8(k), got, want)
		}
	}
}
