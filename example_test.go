package b24gosdk_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/oauth"
)

// These examples are the recipes llms.txt hands to an AI agent. They live here
// so the compiler checks them: a recipe that stops compiling is a recipe that
// would have sent an agent down a dead end.

// The universal call: any REST method by name, through an inbound webhook.
// The webhook URL's path is the secret, so it comes from the environment.
func ExampleClient_Core() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))

	res, err := client.Core().Call(context.Background(), "crm.deal.add", map[string]any{
		"fields": map[string]any{"TITLE": "New deal"},
	})
	if err != nil {
		log.Fatal(err)
	}

	// An identifier arrives as a number in some families and a quoted number in
	// others; b24.ID decodes both.
	var dealID b24.ID
	if err := json.Unmarshal(res.Result, &dealID); err != nil {
		log.Fatal(err)
	}
	fmt.Println("created deal", dealID)
}

// Reading a result: unwrap the single-key envelope many methods use, and cope
// with the five ways Bitrix24 spells "empty".
func ExampleUnwrap() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))

	res, err := client.Core().Call(context.Background(), "tasks.task.get", map[string]any{"taskId": 42})
	if err != nil {
		log.Fatal(err)
	}

	raw, ok := b24.Unwrap(res.Result, "task")
	if !ok {
		// Exact match missed — see what the portal actually returned.
		keys, _ := b24.Keys(res.Result)
		log.Fatalf("no task in result; keys: %v", keys)
	}
	var task struct {
		ID    b24.ID `json:"id"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(raw, &task); err != nil {
		log.Fatal(err)
	}

	// select takes UF_TASK_WEBDAV_FILES, the answer carries ufTaskWebdavFiles.
	files, _ := b24.UnwrapFold(raw, "UF_TASK_WEBDAV_FILES")
	if b24.IsEmpty(files) {
		fmt.Println("no files attached")
	}
}

// Walking a list. Err after the loop is not optional: Next reports false both
// at the end of the list and on failure.
func ExampleCore_Pages() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))

	p, err := client.Core().Pages("crm.deal.list", map[string]any{
		"select": []any{"ID", "TITLE"},
	})
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	for p.Next(ctx) {
		for _, row := range p.Rows() {
			var deal struct {
				ID    b24.ID `json:"ID"`
				Title string `json:"TITLE"`
			}
			if err := json.Unmarshal(row, &deal); err != nil {
				log.Fatal(err)
			}
			fmt.Println(deal.ID, deal.Title)
		}
	}
	if err := p.Err(); err != nil {
		log.Fatal(err)
	}
}

// A big export pages by id instead of by offset, so a deep page costs the same
// as the first.
func ExampleCore_Scan() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))

	p, err := client.Core().Scan("crm.deal.list", nil)
	if err != nil {
		log.Fatal(err)
	}
	for p.Next(context.Background()) {
		fmt.Println("rows so far:", p.Count())
	}
	if err := p.Err(); err != nil {
		log.Fatal(err)
	}
}

// A chained batch: create a contact, then comment on it in the same request.
func ExampleCore_CallBatch() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))

	b := b24.NewBatch()
	// A chain MUST halt: a failed producer's $result is substituted as a literal
	// string rather than erroring, so the consumer would run with a corrupted
	// parameter.
	b.Halt = true
	if err := b.AddAs("c", "crm.contact.add", map[string]any{
		"fields": map[string]any{"NAME": "Ann"},
	}); err != nil {
		log.Fatal(err)
	}
	// No path segments: crm.contact.add answers with the bare id.
	ref, err := b24.Ref("c")
	if err != nil {
		log.Fatal(err)
	}
	if err := b.AddAs("note", "crm.timeline.comment.add", map[string]any{
		"fields": map[string]any{"ENTITY_ID": ref, "ENTITY_TYPE": "contact"},
	}); err != nil {
		log.Fatal(err)
	}

	res, err := client.Core().CallBatch(context.Background(), b)
	if err != nil {
		log.Fatal(err)
	}
	raw, err := res.Get("c")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("new contact:", string(raw))
}

// Many independent commands: this is the one that chunks. A batch error is
// PARTIAL, so the result must not be thrown away with it.
func ExampleCore_CallBatchChunked() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))

	b := b24.NewBatch()
	for _, name := range []string{"Ann", "Bob", "Cid"} {
		if _, err := b.Add("crm.contact.add", map[string]any{
			"fields": map[string]any{"NAME": name},
		}); err != nil {
			log.Fatal(err)
		}
	}

	res, err := client.Core().CallBatchChunked(context.Background(), b)
	var be *b24.BatchError
	if errors.As(err, &be) {
		// be.Failed is what failed; res holds everything that succeeded.
		// Rebuild a batch from be.Failed rather than replaying the whole thing.
		for id := range be.Failed {
			fmt.Println("failed:", id, "executed:", res.Executed(id))
		}
	} else if err != nil {
		log.Fatal(err)
	}
}

// Create n things and get n ids back — the batch a real integration writes.
//
// The ids line up with the commands positionally, and a command that produced
// none leaves a zero rather than shortening the slice: dropping the gaps would
// slide every later id onto the wrong entity, which is not an error anywhere.
func ExampleBatchResult_IDs() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))

	titles := []string{"Deal A", "Deal B", "Deal C"}
	b := b24.NewBatch()
	for _, title := range titles {
		if _, err := b.Add("crm.deal.add", b24.Params{
			"fields": b24.Params{"TITLE": title},
		}); err != nil {
			log.Fatal(err)
		}
	}

	res, err := client.Core().CallBatchChunked(context.Background(), b)
	if err != nil && res == nil {
		log.Fatal(err) // the call itself failed; nothing committed
	}

	ids, idErr := res.IDs()
	if idErr != nil {
		// Some commands produced no id. The rest did, and they already exist on
		// the portal — do not throw them away with the error.
		fmt.Println("incomplete:", idErr)
	}
	for i, id := range ids {
		if id.IsZero() {
			continue
		}
		fmt.Println(titles[i], "->", id)
	}
}

// Phones and emails: which keys a row carries decides what the server does, and
// rows you do not mention are left alone.
func ExampleMultifieldAdd() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))

	var existingRowID b24.ID = 55

	_, err := client.Core().Call(context.Background(), "crm.contact.update", map[string]any{
		"id": 42,
		"fields": map[string]any{
			"PHONE": []map[string]any{
				b24.MultifieldAdd("+7 900 000-00-00", "MOBILE"), // no ID -> adds
				b24.MultifieldSet(existingRowID, "+7 900 111-11-11"),
				b24.MultifieldDelete(existingRowID),
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// An OAuth application, with the SDK renewing the access token on its own.
func ExampleWithTokenRefresher() {
	oauthClient := oauth.NewClient(os.Getenv("B24_CLIENT_ID"), os.Getenv("B24_CLIENT_SECRET"))

	resp, err := oauthClient.ExchangeCode(context.Background(), "code-from-redirect")
	if err != nil {
		log.Fatal(err)
	}

	// The auth server rotates the refresh token on every renewal, so the new
	// pair has to be persisted or the next restart starts from a dead token.
	refresher := oauth.NewRefresher(oauthClient, resp.RefreshToken, func(t oauth.TokenResponse) {
		storeTokens(t.AccessToken, t.RefreshToken)
	})

	client := b24.NewOAuthClient(resp.ClientEndpoint, resp.AccessToken,
		b24.WithTokenRefresher(refresher.Refresh))

	if _, err := client.Core().Call(context.Background(), "user.current", nil); err != nil {
		log.Fatal(err)
	}
}

// The install event is the only time the tokens arrive — persist them, and
// verify the event before acting on it.
func ExampleParseOnAppInstallRequest() {
	http.HandleFunc("/b24/install", func(w http.ResponseWriter, r *http.Request) {
		ev, err := b24.ParseOnAppInstallRequest(r)
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		// At the first install there is no application_token to compare with,
		// and anyone can send this POST: check its token with the authorization
		// server before storing anything for its member_id.
		info, err := b24.VerifyAppAuth(r.Context(), &ev.Auth, os.Getenv("B24_CLIENT_ID"))
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		_ = info.ClientEndpoint // the portal address for background work, from the server
		storeTokens(ev.Auth.AccessToken, ev.Auth.RefreshToken)
		storeApplicationToken(ev.Auth.MemberID, ev.Auth.ApplicationToken)
	})

	// Every later event carries the same application_token; compare it against
	// what the install stored, in constant time.
	http.HandleFunc("/b24/events", func(w http.ResponseWriter, r *http.Request) {
		ev, err := b24.ParseOnAppUninstallRequest(r)
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if !ev.Auth.VerifyApplicationToken(savedApplicationToken(ev.Auth.MemberID)) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	})
}

// A page opened inside Bitrix24 receives its tokens in the POST body.
func ExampleParseAppRequest() {
	http.HandleFunc("/b24/app", func(w http.ResponseWriter, r *http.Request) {
		req, err := b24.ParseAppRequest(r)
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		// Anyone can send this POST: check it with the authorization server
		// before building a client from its DOMAIN.
		if _, err := b24.VerifyAppRequest(r.Context(), req, os.Getenv("B24_CLIENT_ID")); err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		client, err := b24.NewClientFromAppRequest(req)
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if _, err := client.Core().Call(r.Context(), "user.current", nil); err != nil {
			http.Error(w, "upstream", http.StatusBadGateway)
			return
		}
	})
}

// A file rides as base64 inside the JSON params — no multipart needed.
func ExampleCore_Call_file() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))
	content := []byte("report body")

	_, err := client.Core().Call(context.Background(), "disk.folder.uploadfile", map[string]any{
		"id":          123,
		"data":        map[string]any{"NAME": "report.txt"},
		"fileContent": []string{"report.txt", base64.StdEncoding.EncodeToString(content)},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// Reacting to an API error by code.
func ExampleAPIError() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))

	_, err := client.Core().Call(context.Background(), "crm.deal.list", nil)
	var apiErr *b24.APIError
	if errors.As(err, &apiErr) {
		fmt.Println(apiErr.Code, apiErr.Description, apiErr.HTTPStatus)
	}
}

// Calling REST 3.0. The base URL alone selects the version: /rest/api/ instead
// of /rest/. Filters are arrays there and paging goes through the pagination
// parameter rather than start/next — which is why Pages and Scan refuse a v3
// client instead of walking one page and calling the list finished.
func ExampleNewClient_restV3() {
	// v1 would be https://portal.bitrix24.ru/rest/1/TOKEN/
	client := b24.NewClient("https://portal.bitrix24.ru/rest/api/1/TOKEN/")

	for page := 1; ; page++ {
		res, err := client.Core().Call(context.Background(), "tasks.task.list", b24.Params{
			"select":     []string{"id", "title"},
			"filter":     [][]any{{"id", ">", 500}},
			"pagination": b24.Params{"limit": 50, "page": page},
		}, b24.WithIdempotent())
		if err != nil {
			log.Fatal(err)
		}

		items, ok := b24.Unwrap(res.Result, "items")
		if !ok || b24.IsEmpty(items) {
			break // v3 sends no next: an empty page is the end of the list
		}
		fmt.Println(string(items))
	}
}

// A REST 3.0 validation error. Its code and message are the same generic pair
// for every rejected request, so the field names in Validation are the only
// part that says what was actually wrong.
func ExampleAPIError_validation() {
	client := b24.NewClient("https://portal.bitrix24.ru/rest/api/1/TOKEN/")

	_, err := client.Core().Call(context.Background(), "tasks.task.get", nil, b24.WithIdempotent())
	if errors.Is(err, b24.ErrV3Validation) {
		var apiErr *b24.APIError
		if errors.As(err, &apiErr) {
			for _, v := range apiErr.Validation {
				fmt.Printf("field %s: %s\n", v.Field, v.Message)
			}
		}
	}
}

// Asking what shape arrived before decoding it. ONE field answers with more
// than one shape, and which one depends on the data: a single-value product
// property is an object, a multiple one an array of the same objects.
func ExampleResult_Kind() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))

	res, err := client.Core().Call(context.Background(), "catalog.product.get",
		b24.Params{"id": 105}, b24.WithIdempotent())
	if err != nil {
		log.Fatal(err)
	}
	raw, ok := b24.Unwrap(res.Result, "product", "property411")
	if !ok {
		log.Fatal("no property411 in result")
	}

	type value struct {
		Value string `json:"value"`
	}
	var values []value
	switch b24.Result(raw).Kind() {
	case b24.KindArray:
		err = json.Unmarshal(raw, &values)
	case b24.KindObject:
		var one value
		err = json.Unmarshal(raw, &one)
		values = []value{one}
	case b24.KindNull:
		values = nil
	default:
		// A single-value list property holding only ONE list value is
		// reclassified as a Yes/No field, and then arrives as the string "N".
		err = fmt.Errorf("property411 came back as a %v", b24.Result(raw).Kind())
	}
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(values))
}

// Newest first, with a bound on ONE page instead of on the whole export.
//
// A walk takes a single ctx for the entire loop, so without WithCallOptions the
// only choices are a deadline on the whole scan or no bound at all on a page
// that stalls.
func ExampleWithDescending() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))

	p, err := client.Core().Scan("crm.deal.list", b24.Params{
		"select": []any{"ID", "TITLE"},
	},
		b24.WithDescending(),
		b24.WithCallOptions(b24.WithTimeout(30*time.Second)),
	)
	if err != nil {
		log.Fatal(err)
	}
	for p.Next(context.Background()) {
		for _, row := range p.Rows() {
			var d struct {
				ID b24.ID `json:"ID"`
			}
			if err := json.Unmarshal(row, &d); err != nil {
				log.Fatal(err)
			}
			fmt.Println(d.ID)
		}
	}
	if err := p.Err(); err != nil { // ALWAYS: Next is false at the end AND on error
		log.Fatal(err)
	}
}

// The first n rows, without paying for a page nobody reads.
//
// Breaking out of the inner range over Rows does not stop the walk: the outer
// condition is evaluated again after the break, and that condition is a call to
// the portal. Take stops where it was asked to.
func ExamplePager_Take() {
	client := b24.NewClient(os.Getenv("B24_WEBHOOK_URL"))

	p, err := client.Core().Scan("crm.deal.list", b24.Params{
		"select": []any{"ID", "TITLE"},
	}, b24.WithDescending()) // newest first
	if err != nil {
		log.Fatal(err)
	}

	rows, err := p.Take(context.Background(), 45)
	if err != nil { // fewer than 45 rows come back with it, not instead of it
		log.Fatal(err)
	}
	for _, row := range rows {
		var deal struct {
			ID    b24.ID `json:"ID"`
			Title string `json:"TITLE"`
		}
		if err := json.Unmarshal(row, &deal); err != nil {
			log.Fatal(err)
		}
		fmt.Println(deal.ID, deal.Title)
	}
	fmt.Println(p.Count(), "rows taken") // 45, not the 50 that were fetched
}

func storeTokens(access, refresh string)           {}
func storeApplicationToken(memberID, token string) {}
func savedApplicationToken(memberID string) string { return "" }
