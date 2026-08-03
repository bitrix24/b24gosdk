// Package b24gosdk is a client for the Bitrix24 REST API.
//
// There are two ways to authorize REST calls, and the SDK covers both.
//
// An inbound webhook carries its secret in the URL and needs no further setup:
//
//	client := b24gosdk.NewClient(webhookURL)
//	res, err := client.Core().Call(ctx, "crm.deal.add", map[string]any{
//		"fields": map[string]any{"TITLE": "New Deal"},
//	})
//
// An application authorizes over OAuth 2.0 and calls REST with an access token
// that lives about an hour. Tokens reach an application in two ways: with the
// POST data of an application page, parsed by ParseAppRequest, and with the
// install event, parsed by ParseOnAppInstallRequest. Both carry a refresh token,
// which is what keeps an application working afterwards:
//
//	req, err := b24gosdk.ParseAppRequest(r)
//	client, err := b24gosdk.NewClientFromAppRequest(req)
//
// Pass WithTokenRefresher to have the SDK renew an expired token on its own;
// oauth.Refresher implements renewal including the rotation of refresh tokens.
//
// Every REST method is called the same way, by name, through Core. The SDK
// ships no per-method wrappers: a method Bitrix24 released today is callable
// today, and nothing has to be regenerated when the API grows.
//
//	res, err := client.Core().Call(ctx, "crm.deal.list", params)
//
// Call returns the pagination metadata of list methods as well; CallJSON
// returns just the result, and CallMultipart uploads files.
//
// Up to 50 calls travel in one request, for one rate-limit token instead of
// fifty, through Batch and CallBatch; Ref feeds one command's result into the
// parameters of the next. CallBatchChunked splits many INDEPENDENT commands at
// the server's limit — a $result reference cannot cross that boundary.
//
//	b := b24gosdk.NewBatch()
//	b.AddAs("c", "crm.contact.add", map[string]any{"fields": fields})
//	res, err := client.Core().CallBatch(ctx, b)
//
// Errors reported by the API are returned as *APIError, so a specific code can
// be matched with errors.As. Rate limit errors are retried by the SDK itself.
package b24gosdk
