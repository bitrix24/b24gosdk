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
//	_, err = b24gosdk.VerifyAppRequest(ctx, req, clientID) // anyone can send that POST
//	client, err := b24gosdk.NewClientFromAppRequest(req)
//
// Neither request authenticates itself: verify an application page request
// with VerifyAppRequest and an install event with VerifyAppAuth before trusting
// or storing anything from them.
//
// Pass WithTokenRefresher to have the SDK renew an expired token on its own;
// oauth.Refresher implements renewal including the rotation of refresh tokens.
//
// Core can call any REST method by name. The user package provides typed
// profile and user methods, and the crm and tasks packages provide selected
// typed REST 3.0 methods. Construct a typed client with an existing Core.
//
//	res, err := client.Core().Call(ctx, "crm.deal.list", params)
//
// Call returns the pagination metadata of list methods as well; CallJSON
// returns just the result, and CallMultipart uploads files. Params is a shorter
// name for the map[string]any those parameters travel in.
//
// # Walking a list
//
// Pages follows the server's own cursor; Scan pages by id instead, so a deep
// page of a large export costs the same as the first one. Both are safer than
// hand-rolling the loop: the ABSENCE of next ends a list (next:0 is a real
// offset), a method that ignores the cursor is caught rather than looped
// forever, and an error surfaces from Err after the loop instead of vanishing.
//
//	p, err := client.Core().Scan("crm.deal.list", nil,
//		b24gosdk.WithDescending(),                                   // newest first
//		b24gosdk.WithCallOptions(b24gosdk.WithTimeout(30*time.Second))) // bound ONE page
//	for p.Next(ctx) {
//		for _, row := range p.Rows() { … }
//	}
//	return p.Err()
//
// Pager.Take bounds a walk by a row count. It is not sugar: a break inside the
// inner loop leaves the outer condition — a call to the portal — to be evaluated
// again, so "the first 45" written by hand fetches a page it never reads.
//
// # Reading a result
//
// Unwrap strips the single-key object many methods wrap their payload in;
// UnwrapFold does it when the portal renamed the field; Keys shows what
// actually came back. IsEmpty answers whether anything is there, across the
// five ways Bitrix24 spells emptiness, and Result.Kind answers what is there —
// one field arrives as an object or as an array depending on the DATA, so the
// shape is worth asking about before choosing a decode target. ID decodes an
// identifier whether it arrives as a number or as a quoted number.
//
// # Batch
//
// Up to 50 calls travel in one request, for one token of the FREQUENCY limit
// instead of fifty, through Batch and CallBatch; Ref feeds one command's result
// into the parameters of the next, and commands run in the order they were
// added. CallBatchChunked splits many INDEPENDENT commands at the server's
// limit — a $result reference cannot cross that boundary.
//
//	b := b24gosdk.NewBatch()
//	b.AddAs("c", "crm.contact.add", map[string]any{"fields": fields})
//	res, err := client.Core().CallBatch(ctx, b)
//
// What a batch does not save is the work: the commands run sequentially on the
// portal, their execution time is still charged to the resource-intensity limit,
// and one request is not a quick one — 50 crm.deal.add take half a minute inside
// it. A client timeout shorter than that cuts the connection after part of the
// entities exist, and their ids are lost with the response. See Batch.
//
// A batch failure is PARTIAL: the server answers HTTP 200 with per-command
// errors, so BatchError carries the result alongside them and it must not be
// discarded. Per-command next and total live in BatchResult.Next and .Total,
// not inside each command's result. BatchResult.IDs reads the identifiers out
// of a batch of adds, one entry per command so the gaps left by the ones that
// failed do not shift the rest.
//
// # REST 3.0
//
// Pass a base URL with the /rest/api/ segment and calls go to REST 3.0. Nothing
// else is needed and there is no version option: the URL states the version
// already, since without /api/ the portal runs the v1 method of that name.
//
//	client := b24gosdk.NewClient("https://portal.bitrix24.ru/rest/api/1/TOKEN/")
//
// The success envelope is the v1 one, so Call, Result, Unwrap and the rest are
// unchanged; error codes arrive nested and are parsed into the same *APIError,
// with Validation carrying the fields a request was rejected over.
//
// Pages, Scan, CallBatch and CallBatchChunked do NOT work on v3 and refuse with
// ErrV3WalkUnsupported and ErrV3BatchUnsupported rather than half-work — v3
// paginates on its own pagination parameter and has a different batch protocol.
// Both sentinels name what to call instead.
//
// # Errors
//
// Errors reported by the API are returned as *APIError. Match a code with
// errors.Is and the ErrorCode constants, never with == on a string. Retry is
// decided by "did the request execute?", not by "was it transient?", so an
// ambiguous failure is replayed only for a call marked WithIdempotent.
//
// # Testing, and writing integrations with an AI agent
//
// Package b24test provides a fake portal and wire fixtures, so an integration
// is tested without a network or a real portal. llms.txt in the repository
// root is an entry point for an AI coding agent writing an integration.
package b24gosdk
