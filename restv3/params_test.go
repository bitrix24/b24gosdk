package restv3_test

import (
	"encoding/json"
	"testing"

	"github.com/bitrix24/b24gosdk/restv3"
)

func TestOrderMarshalJSON(t *testing.T) {
	order := restv3.Order{{Field: "title", Direction: restv3.Asc}, {Field: "id", Direction: restv3.Desc}}
	got, err := json.Marshal(order)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"title":"ASC","id":"DESC"}`
	if string(got) != want {
		t.Fatalf("order = %s, want %s", got, want)
	}

	if _, err := json.Marshal(append(order, order[0])); err == nil {
		t.Fatal("duplicate sort field accepted")
	}
}
