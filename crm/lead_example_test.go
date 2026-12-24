package crm_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/crm"
	"github.com/bitrix24/b24gosdk/restv3"
)

// Find leads whose city starts with Бор. The portal applies the mask and
// access checks. This local server only supplies a sample response.
func ExampleClient_LeadList_like() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"result":{"items":[{"id":11},{"id":12}]}}`)
	}))
	defer server.Close()

	// On a test portal, use its REST 3.0 webhook and your own test lead IDs.
	client := crm.New(b24.NewClient(server.URL + "/rest/api/1/example/").Core())
	ids := []int{11, 12, 13, 14, 15}
	leads, err := client.LeadList(context.Background(), crm.LeadListParams{
		Select: []string{"id"},
		Filter: restv3.Filter{
			[]any{"id", "in", ids},
			[]any{"address.city", "like", "Бор%"},
		},
		Order: restv3.Order{{Field: "id", Direction: restv3.Asc}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, lead := range leads {
		fmt.Println(lead.ID)
	}
	// Output:
	// 11
	// 12
}
