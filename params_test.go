package b24gosdk_test

import (
	"context"
	"testing"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/b24test"
)

// Params must be an ALIAS of map[string]any, not a defined type.
//
// These four assignments are the whole contract, and they are checked by the
// compiler rather than at run time — which is the only place the difference can
// be seen. Turning Params into `type Params map[string]any` would still compile
// its own declaration and still pass any test that only builds a Params and
// reads it back; it would break at every call site that already holds a
// map[string]any, and at every nested literal that mixes the two spellings.
var (
	_ map[string]any = b24.Params{}     // a Params satisfies a map parameter
	_ b24.Params     = map[string]any{} // and a map satisfies a Params parameter
	_                = b24.Params{"fields": map[string]any{"TITLE": "x"}}
	_                = map[string]any{"fields": b24.Params{"TITLE": "x"}}
)

// A Params literal must reach the wire as the same JSON object a map does,
// including where the SDK re-encodes params on its way through Batch and the
// pager. If Params were ever given its own MarshalJSON, or stopped being a map
// at all, this is what would notice.
func TestParamsTravelsTheWireAsAPlainObject(t *testing.T) {
	p := b24test.NewPortal(t)
	p.On("crm.deal.add", b24test.Result(1))

	_, err := p.Client().Core().Call(context.Background(), "crm.deal.add", b24.Params{
		"fields": b24.Params{"TITLE": "New deal", "OPPORTUNITY": 100},
	})
	if err != nil {
		t.Fatalf("Call: %v", err)
	}

	got := p.CallsTo("crm.deal.add")
	if len(got) != 1 {
		t.Fatalf("calls = %d, want 1", len(got))
	}
	fields, ok := got[0].Params["fields"].(map[string]any)
	if !ok {
		t.Fatalf("fields did not arrive as a JSON object: %#v", got[0].Params["fields"])
	}
	if fields["TITLE"] != "New deal" {
		t.Errorf("TITLE = %v, want %q", fields["TITLE"], "New deal")
	}
}
