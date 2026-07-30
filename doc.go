// Package b24gosdk is a client for the Bitrix24 REST API.
//
// There are two ways to authorize REST calls, and the SDK covers both.
//
// An inbound webhook carries its secret in the URL and needs no further setup:
//
//	client := b24gosdk.NewClient(webhookURL)
//	res, err := client.CRM().Deal().Add(ctx, map[string]any{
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
// Methods listed in methods.list are available as typed chains, for example
// client.CRM().Deal().Add. Any other method can be called through Core:
//
//	res, err := client.Core().Call(ctx, "crm.deal.list", params)
//
// Call returns the pagination metadata of list methods as well; CallJSON
// returns just the result, and CallMultipart uploads files.
//
// Errors reported by the API are returned as *APIError, so a specific code can
// be matched with errors.As. Rate limit errors are retried by the SDK itself.
package b24gosdk
