# Changelog

Every notable change to the project is recorded in this file.

The format is [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and
version numbering follows [semver](https://semver.org/).

## [Unreleased]

### Added

- A runnable example and regression tests for `crm.Client.LeadList` with a REST 3.0
  `like` filter on the lead's city, supported by the SDK since v0.3.0.

## [0.3.0] — 2026-12-21

### Added

- Typed REST methods for profiles and users (`profile`, `user.current`,
  `user.get`), CRM deals (`crm.deal.get`, `crm.deal.list`,
  `crm.deal.add`), and tasks (`tasks.task.get`, `tasks.task.list`).
  The CRM and task methods use REST 3.0 and share list parameters through
  the `restv3` package. All typed clients reuse the existing `Core`.
- Typed REST 3.0 get, list, add and update methods for CRM contacts and
  companies, and typed task creation and updates. Request types can represent
  partial updates, including explicit empty values where the API permits them.
- `user.Client.Admin` checks whether the current user can manage application
  settings (`user.admin`). `user.Client.Fields` returns localized field labels
  (`user.fields`). Both use the classic REST endpoint.
- `tasks.Client.Delete` calls `tasks.task.delete` on REST 3.0 and returns the
  success flag. An absent flag is an error.
- Typed REST 3.0 methods for lead creation, retrieval, listing and updates,
  deal updates, and deletion of leads, deals, contacts and companies.
  Each of these four CRM entities also has a field.list method for reading
  portal-specific field metadata, including custom fields.

## [0.2.1] — 2026-12-20

### Security

- **`VerifyAppRequest` and `VerifyAppAuth` — forged application requests are no
  longer taken at their word** ([GHSA-457f-f96j-gfhx](https://github.com/bitrix24/b24gosdk/security/advisories/GHSA-457f-f96j-gfhx)).
  The application page POST comes through the user's browser, so anyone can
  send it. `ParseAppRequest` checked `DOMAIN` for syntax only, and the
  documented flow `ParseAppRequest` → `NewClientFromAppRequest` built a client
  for whatever host the sender named — any domain, IP address or port. That
  host received the token, and with `WithTokenRefresher` every renewed one, and
  its answers (`user.admin = true`) came back as the portal's.

  `VerifyAppRequest(ctx, req, clientID)` sends `AUTH_ID` to `app.info` on the
  authorization server, never to the request's `DOMAIN`, and accepts
  the request only if the token was issued to `clientID` on the portal with the
  request's `member_id` and `DOMAIN`. A mismatch wraps the new
  `ErrAppRequestNotVerified`; a token the server rejects comes back as
  `*APIError`. It returns `AppInfo` with what the server reported.

  The same check covers the install event: `VerifyAppAuth(ctx, &evt.Auth,
  clientID)`. At installation there is no saved `application_token` to compare
  with, so a forged `ONAPPINSTALL` could plant an endpoint of the sender's
  choice for someone else's `member_id`. `VerifyAppAuth` also requires the
  event's `client_endpoint` to be the one the server reports.

  The token is checked with `oauth.bitrix24.tech` or `oauth.bitrix.info` — the
  servers for Russia and for the rest of the world. `SERVER_ENDPOINT` picks
  which one is asked first, but only between these two; a server that does not
  know the token hands over to the other. When `app.info` reports no
  `install.domain`, the host of `install.client_endpoint` stands in for it.

  The README in both languages, `llms.txt`, the package overview and the
  examples now call the checks before building a client or storing tokens, and
  the godoc of `ParseAppRequest`, `ParseOnAppInstallRequest`, `ClientEndpoint`
  and `NewClientFromAppRequest` says that parsing does not authenticate.
  Existing signatures are unchanged: code that does not call `VerifyAppRequest`
  and `VerifyAppAuth` is still exposed, so add the calls.

## [0.2.0] — 2026-08-06

Everything here was found by porting 17 tutorials from the Bitrix24
documentation onto `v0.1.0` and **running them against a live portal**. Not one
entry was derived by reasoning: each is code that on v0.1.0 either could not be
written at all, or was written and did not work.

The changes are additive: not one `v0.1.0` signature was altered.

The batch command-order bug found by the same run does not belong in this
section: it was fixed **before publication** and went into `0.1.0` — see the
`rest.batch` entry below.

### Added

- **REST API 3.0 — from the call's URL.** To call the new version's methods it
  is enough to pass a URL with the `/rest/api/` segment. There is no option for
  it and there will not be one:

  ```go
  client := b24.NewClient("https://portal.bitrix24.ru/rest/api/1/TOKEN/")
  res, err := client.Core().Call(ctx, "tasks.task.list", b24.Params{
  	"select":     []string{"id", "title"},
  	"pagination": b24.Params{"limit": 20, "page": 1},
  })
  ```

  The version is derived from the URL because the URL sets it anyway: without
  `/api/`, the portal runs the old version's method or answers "method not
  found". A second source of truth could be made to disagree with the first —
  say "version 3" and forget `/api/` — and then every call would go to v1 and be
  decoded by the rules of v3.

  Exactly one thing was in the way: the SDK unconditionally appended `.json` to
  the method, and v3 does not accept that suffix —
  `…/rest/api/1/TOKEN/documentation` answers 200 while `documentation.json`
  answers 404, "Метод `documentation.json` не найден". The suffix is now
  appended for v1 only, and **v1's behaviour did not change in any respect** —
  there are separate regression tests for that.

  The **success** envelope of v3 is the same as v1's, so `CallResult`, `Result`,
  `Kind`, `Unwrap`, `IsEmpty` and `ID` work unchanged.

- **Parsing REST 3.0 errors.** In v3 the code and the text sit in a nested
  object (`{"error":{"code":…,"message":…}}`) rather than flat — `*APIError` is
  filled in from both shapes, and `errors.Is`, `CodeOf` and the whole taxonomy
  keep working.

  The shape is chosen by the **type of the `error` field, not by the version of
  the URL**: a v3 URL answers with both. Measured: `…/rest/api/…/tasks.task.get`
  with `{"id":"abc"}` answers HTTP 500 and a **flat** body
  `{"error":"INTERNAL_SERVER_ERROR",…}` — that is the REST gateway in front of
  the v3 controller reporting. Parsing by version would have lost the code of
  every such error, `QUERY_LIMIT_EXCEEDED` — on which retries rest — included.

  The versions' codes differ, and the SDK folds **one** of them onto the old
  one: the one that means the same thing in both versions.
  `errors.Is(err, ErrMethodNotFound)` fires on
  `BITRIX_REST_V3_EXCEPTION_METHODNOTFOUNDEXCEPTION` too. The rest are not
  folded, deliberately: `…_ACCESSDENIEDEXCEPTION` looks like `ACCESS_DENIED`,
  but v3 answers with it on a wrong webhook token as well, where v1 answers
  `INVALID_CREDENTIALS` — one v3 code covers two v1 codes, and folding it would
  make the "the rights are wrong, the credentials are fine" branch fire on dead
  credentials. For those there are `ErrV3Validation`, `ErrV3EntityNotFound`,
  `ErrV3AccessDenied` and the `CodeV3*` constants.

  The `BITRIX_REST_V3_EXCEPTION_` prefix is **not universal** and a code must
  not be derived from it: `crm.deal.timeline.activity.email.list` on a bad `id`
  answers `CRM_EMAIL_INVALID_REQUEST` in the same envelope. `CodeOf` therefore
  returns the code **as it arrived**, untranslated: it goes into a log, and a
  foreign code there would send the reader hunting for a string the portal never
  sent.

- **`APIError.Validation`** — the fields a v3 request was rejected over. The
  code and the text of every such error are equally generic
  ("Ошибка при валидации объекта запроса"), so the list of fields is the only
  part that says what exactly is wrong. v1 has no equivalent; there it is empty.

- **`Result` with `Kind()`.** One and the same field is answered by Bitrix24
  with more than one shape, and which one it is depends on the **data**, not on
  the method: a product property with a single value arrives as an object, one
  with several as an array of those same objects; and a list property whose list
  holds a single value is quietly reclassified into a yes/no, the value arriving
  as a bare string `"N"`. Decoding without asking "what actually came back"
  turns this into `cannot unmarshal object into Go value of type []T` — an error
  about Go, not about the portal. The workaround existed: sniffing the first
  byte of the JSON by hand at every such place.

  `Kind` answers the question `IsEmpty` does not cover: `IsEmpty` collapses the
  five spellings of emptiness into one boolean, `Kind` tells them apart — one
  that came back `null` holds no value, while one that came back `""` holds the
  scalar the field was reclassified into.

  ```go
  switch b24.Result(raw).Kind() {
  case b24.KindArray:  err = json.Unmarshal(raw, &values)
  case b24.KindObject: … // a single value
  case b24.KindNull:   values = nil
  }
  ```

  The shape is read off the leading token and is **not validated**: the
  validator is the `Unmarshal` that follows it, which reports broken JSON with a
  position — something a shape check cannot do. The three literals (`null`,
  `true`, `false`) are matched **whole**, so a value that begins with `n`, `t`
  or `f` but spells something else is `KindInvalid` rather than a silent branch.

- **`WithDescending`** — walking a list from the end, newest first.

  In `Pages` this is sugar over the `order` parameter. In `Scan` it is not: a
  descending scan has **two halves**, and writing one without the other is a
  silent bug. `Scan` pages by id: it sorts by id and filters on the last one
  seen. Ascending, that is the pair `order ASC` + `filter >id`. Flip only the
  ordering and you get `order DESC` + `filter >id` — a request for rows
  **above** the newest one already seen, of which there are none: the walk gets
  an empty second page, stops, and reports a complete export that holds only the
  first page. The option flips both: `order DESC` + `filter <id`.

- **`WithCallOptions`** — passing a `CallOption` through to every request of a
  walk, and **`WithTimeout`** — bounding one call, which is what the pass-through
  is for.

  `Pages`/`Scan` make one call per page and give no way to reach those calls.
  And a walk takes **one** `ctx` for the whole loop, so without this pair the
  choice is: a deadline on the entire export — and then a 200-page scan has to
  guess its own duration up front — or no bound at all on a page that hangs.
  There is no other way to say "as long as it takes, but no single page hangs
  for more than 30 seconds".

  `WithTimeout` bounds everything the SDK does for one call: the attempt, the
  pauses between retries, and a token renewal if one turns out to be needed. The
  deadline is derived **once**, and that is exactly why — derived per attempt, it
  would let a call with three retries take three times what was asked for. It
  combines with the caller's own deadline, and the earlier one wins. This is
  **not** `http.Client.Timeout`, which bounds each HTTP request separately and
  therefore allows a multiple of the time on a call with retries.

  A walk stays idempotent whatever options are passed: `WithIdempotent` is
  applied first, the caller's options are appended after it and cannot take it
  away.

- **`Pager.Take`** — take `n` rows and stop, without paying for a page nobody
  will read.

  The obvious way to write "take 45 deals" spends an extra request silently. A
  `break` inside the loop over `Rows()` leaves the inner loop only, after which
  **the outer condition is evaluated again** — and that is a call to the portal.
  The code compiles, looks right and hands back the right rows; the only thing
  in excess is the rate-limit token spent on a page nobody reads. The correct
  form puts the cut-off in the loop header (`for len(taken) < want &&
  p.Next(ctx)`), but you have to know it; `Take` is that same form, packaged.

  `Take` returns fewer than `n` rows only at the end of a list or on an error,
  and it returns the error **alongside** the rows already read: a walk that
  failed on the third page did read the first two.

  Rows fetched but not handed over are not thrown away: the next `Take` or
  `Next` gives them out **with no request to the portal**, so `Take` and `Next`
  mix freely. The cursor meanwhile follows what was **fetched**, not what was
  handed over — otherwise a `Scan` stopped at row 45 of a 50-row page would ask
  for the next page from row 46 and hand out five rows twice.

  `Count()` counts rows **handed over**: after `Take(ctx, 45)` it is 45, not 50.
  What it cannot count is what the caller did with the rows next: `Next` hands
  over a whole page, and a `break` inside someone else's loop never reaches the
  `Pager`. The godoc of `Count` says so directly, along with the advice to take
  rows through `Take` when their number is what matters.

  A page with no rows, while the server still reports more to come, **ends**
  `Take` with `ErrCursorStalled` rather than being requested again. `Next` hands
  such a page over and leaves the decision to the caller — the loop there
  belongs to them; inside `Take` there is nothing to exit from, and an endless
  run of empty pages would spend the client's limit until the quota ran out. The
  stalled-cursor detector is no help here: the cursor **does** move, it just
  hands nothing over.

  Verified against a live portal (54 deals): `Take(ctx, 45)` — **1** HTTP
  request and `Count() == 45`; the same selection through a loop with a `break`
  — **2** requests and `Count() == 54`; `Take(ctx, 45)` + `Next(ctx)` — still 1
  request, with `Next` handing over the remaining 5 rows of the same page.

- **`Params`** — an alias for `map[string]any`. Bitrix24 parameters are nested,
  and every level of nesting is another whole `map[string]any`. An **alias**
  precisely, not a separate type: a separate type would reject the
  `map[string]any` the caller already has, would demand a conversion at every
  existing site, and would not mix with the ordinary spelling inside one nested
  literal.

- **`BatchResult.IDs`** — the identifiers of what was created, in the order it
  was added.

  "Create N entities and get N identifiers" is the most common batch, and
  reading its result is the same work every time: walk `Order`, call `Get`,
  unmarshal into `ID`, do something about the commands that failed. The last
  part is the interesting one, and it is exactly the part usually skipped at the
  call site.

  A slice as long as `Order` is returned, **always**, aligned with it position
  by position: `ids[i]` is the identifier of the i-th command added. A command
  that produced no identifier leaves a **zero** in its place rather than
  dropping out of the slice. Dropped gaps would slide every later identifier
  onto someone else's entity — and that is not an error anywhere: the
  identifiers are real, they just belong to the wrong thing, and the next
  `update` writes wherever it landed.

  The error names every gap and **wraps** the originals, so `errors.Is` and
  `errors.As` reach the `*APIError` of the command that failed; it is returned
  alongside the identifiers, not instead of them — the successful commands are
  already committed on the portal.

  What is decoded is a result that **is** the identifier (the way the classic
  `*.add` methods answer). A response of another shape — `true` from
  `crm.deal.update`, `{"item":{"id":…}}` from `crm.item.add` — becomes a gap
  quoting the response, rather than a plausible `0`. So does a command that
  answered `null` or `""`: `ID` decodes those to zero as "the field is not
  filled in", but as a whole result it means nothing was identified, and a
  silent zero would be the only gap with no error beside it.

  Verified against a live portal: a batch of 50 `crm.deal.add` → `IDs()`
  returned 50 non-zero identifiers in ascending order, that is, in the order of
  addition; a batch of `crm.deal.update` and `crm.deal.get` — two zeros and an
  error naming both commands and quoting their responses. Everything created was
  deleted by those same identifiers, and its absence verified by reading.

### Changed

- **`Pages`/`Scan` and `CallBatch`/`CallBatchChunked` refuse to work on a v3
  URL** — `ErrV3WalkUnsupported` and `ErrV3BatchUnsupported`, before a request is
  sent.

  v3 has no cursor: `start` is ignored, `next` and `total` are absent from the
  response, and a page is selected by the `pagination` parameter (`page`,
  `limit`, `offset`). Without the refusal a walk would look like it worked: on a
  live portal `Pages` over `tasks.task.list` read the first page, saw no `next`
  and reported a **completed** walk with `Err() == nil` — 2 rows out of 423. A
  partial export that looks like a complete one is the one thing a walk must
  never produce.

  v3 does have a `batch` method, but it is a different protocol: commands go
  into the **root** of the body as `{"method": …, "query": {…}}`, the reply is
  an **array** in submission order (the command keys are discarded), and the
  first failing command aborts the whole request instead of producing
  `result_error`. So `Batch`, `Ref`, `Halt` and `BatchResult` — the v1
  protocol — have nothing to map onto, and the partial failure `BatchError`
  exists for does not happen there. The refusal takes the place of the portal's
  answer to a v1 batch body: `BITRIX_REST_V3_EXCEPTION_INVALIDSELECTEXCEPTION`,
  "Не удается распознать выражение select" — a message about `select` in
  response to a request that has none.

  Both sentinels name what to use instead: `Core.Call` with `pagination`, and
  `Core.Call` with `batch`.

  v1 is unaffected: the version is derived from the URL, and a walk and a batch
  on `/rest/` work as before.

### Verified against a live portal — REST 3.0

Everything below is a cloud portal's answers, captured through the SDK's own
calls.

- `.json`: `…/rest/api/1/TOKEN/documentation` → 200,
  `…/documentation.json` → 404, "Метод `documentation.json` не найден".
- The success envelope matches v1's: `humanresources.employee.count` →
  `{"result":{"total":19},"time":{…}}`, `Unwrap(res.Result, "total")` = `19`.
- Error shapes (9 different ones): nested — `…METHODNOTFOUNDEXCEPTION` (404),
  `…VALIDATION_REQUESTVALIDATIONEXCEPTION` (400, with `validation[{field:"id"}]`),
  `…ENTITYNOTFOUNDEXCEPTION`, `…UNKNOWNDTOPROPERTYEXCEPTION`,
  `…INVALIDSELECTEXCEPTION`, `…INVALIDFILTEREXCEPTION`, `…INVALIDJSONEXCEPTION`,
  `…ACCESSDENIEDEXCEPTION` (401 on a wrong token), and also
  `CRM_EMAIL_INVALID_REQUEST` with no prefix; flat — `INTERNAL_SERVER_ERROR`
  (500) on that same v3 URL.
- `errors.Is(err, ErrMethodNotFound)` = `true`, `CodeOf` = the v3 code as it
  arrived.
- Lists: `tasks.task.list` on v3 has neither `next` nor `total`; `start` is
  **silently ignored** (the same first page), and a v1 filter (`{">ID": …}`) is
  rejected.
- `batch`: works in the v3 format through `Core.Call` (the reply is the array
  `[{"total":19},{"items":[…]}]`); a v1 batch body is rejected.
- `documentation`: 177 methods, 25 of them available over GET. Through `Call` it
  gives `Result == nil` with no error — the response has no envelope.
- v1 on the same portal is unchanged: `profile`, `batch`,
  `ERROR_METHOD_NOT_FOUND`.

Not checked: OAuth authorization on v3, and `CallMultipart` on v3 (the run went
over a webhook; v3 declares a JSON body only).

## [0.1.0] — 2026-08-04

The first version. The declared capabilities: the universal call of any REST
method, and application authorization (webhooks, OAuth, install events, the
application page).

`0.x` means the public API may still change between versions: it will settle
during a shakedown in a real integration, and only after that does a `1.0.0`
make sense — which will freeze the signatures for good.

### Added

- **A taxonomy of error codes: `ErrorCode`, `Code`, `CodeOf`, sentinel errors.**
  An error code is matched with `errors.Is`, not with string equality: a typo in
  a literal compiles, runs, and quietly takes the wrong branch.

  ```go
  if errors.Is(err, b24.ErrMethodNotFound) { … }
  if errors.Is(err, b24.Code("CREATE_DYNAMIC_TYPE_RESTRICTED")) { … }
  ```

  Matching is case-insensitive — the portal sends `QUERY_LIMIT_EXCEEDED`
  upper-cased and `expired_token` lower-cased — and goes **on the code alone**:
  `OVERLOAD_LIMIT` and `QUERY_LIMIT_EXCEEDED` both arrive with HTTP 503, so a
  status-based check would confuse a manual block with a rate limit.

  The set of codes is deliberately open (`ErrorCode` is a string type): the
  portal ships new codes without warning, and a closed enumeration would make a
  new code inexpressible. The `Code*` constants are a spelling aid for the
  frequent ones, not a complete list.

  Found while porting the tutorials onto v0.1.0: they were written against
  `errors.Is`, and without this all that was left was string comparison.

- LICENSE (MIT).
- CI on GitHub Actions: the build, `go vet`, the `gofmt` formatting check, and
  tests with the race detector (`go test -race`).
- `.gitignore`, `CHANGELOG.md`.
- Unit tests for the current behaviour (30 tests, `httptest`, no network):
  `internal/rest` (calls, errors, retries, multipart, URL assembly), the core
  (`auth` injection, options, nil safety), `oauth` (code exchange, renewal,
  errors, `AuthorizeURL`), and the application event parsers.
- Parsing application events out of an `*http.Request`:
  `ParseOnAppInstallRequest`, `ParseOnAppUninstallRequest` (the format is chosen
  by `Content-Type`) and `ParseOnAppInstallForm`, `ParseOnAppUninstallForm` for
  `url.Values`. Bitrix24 sends events as `application/x-www-form-urlencoded`
  with keys of the form `auth[access_token]` — the previous JSON parsers did not
  fire on a real event.
- Tokens in `AppAuth`: `AccessToken`, `RefreshToken`, `ExpiresIn`, `Scope`.
  Without them the install event did not deliver the main thing — the
  authorization data.
- `AppAuth.VerifyApplicationToken` — checking the `application_token` of an
  inbound event against the one saved at install time, compared in constant
  time.
- `AppRequest`, `ParseAppRequest`, `ParseAppRequestForm`,
  `AppRequest.ClientEndpoint` and `NewClientFromAppRequest` — parsing the POST
  data Bitrix24 passes to an application page, and building a client from it.
  Only the request body is read: tokens are not accepted from the query string.
  `DOMAIN` is checked for being a host — a forged value cannot turn into an
  arbitrary URL.
- `Core.Call` — the universal call, returning the response's pagination metadata
  along with the result: `Total` (the total number of records), `Next` (the
  offset of the following page) and `Time`. Without them pagination was
  impossible. `CallJSON` works as before and returns only `result`.
- `oauth.TokenResponse`: the fields `Expires` (the moment the access token
  expires) and `UserID` (who the token was issued for).
- Automatic renewal of the access token: the `WithTokenRefresher` option. On an
  `expired_token` error the SDK renews the token once and replays the request;
  there is no renewal on a timer. Concurrent requests share one renewal, and a
  failed renewal is not repeated for the same token — extra load on the
  authorization server risks getting the application blocked. The replay works
  for file uploads too: files are buffered before the first attempt.
- `oauth.Refresher` (`oauth.NewRefresher`) — a ready implementation of renewal:
  it keeps the current refresh token, rotation included, and hands the new pair
  to a callback to be persisted. `client_secret` never reaches the REST client.
- `Core.AccessToken` — the client's current access token.

- **`WithIdempotent` — the idempotency axis in retries.** The decision to retry
  is now made on the question "did the request execute", not "was the error
  transient":
  - `QUERY_LIMIT_EXCEEDED` — the limiter refused **before** execution, so a
    replay cannot duplicate anything: retried always, as before. **The default
    behaviour has not changed.**
  - A network failure, a timeout, an unreadable body, a 5xx with no code are
    **ambiguous**: the request may have executed. They used not to be retried at
    all; now they can be allowed a retry for a specific call through
    `WithIdempotent()`.
  - `Pages`/`Scan` retry a page themselves — walking a list is a read, and
    without this one dropped connection on page 40 threw away the entire walk.
  - A batch and `CallMultipart` are not retried on an ambiguous failure: a batch
    may hold commands that already committed, and an upload would leave a second
    copy.

  **A walk retries a page and `Call(ctx, "crm.deal.list", …)` does not**, even
  though the method is the same. The asymmetry is deliberate, and it is **not
  about the name**. A walk knows what it is doing by construction: a `Pager` can
  only re-ask the method it was built with, moving a cursor, and no set of
  options will make it write. `Call` has only the string it was handed — and
  reading intent out of a string is what the SDK will not do: the rule "`*.list`
  is a read" would be a guess about every family Bitrix24 has already shipped
  and every one it ships next, applied silently, and on the side where being
  wrong means duplicates. The universal call is universal precisely because the
  name is not interpreted — so on their own reading calls, the caller puts
  `WithIdempotent` there.

  The rule itself is now held by a test, not by prose alone: the same
  `crm.deal.list` is retried inside a walk and is not retried through `Call`.
  The test fails if the asymmetry is "closed" the easiest way — by guessing from
  the name's suffix.

  `Core.Call` and `Core.CallJSON` gained a variadic `...CallOption` parameter.
  For ordinary calls that is compatible; the only thing that breaks is assigning
  the method to a variable of a function type.
- **`b24test`** — a fake portal and fixtures, so that an integration's code is
  tested without a network and without a real portal. `NewPortal` answers by
  method name and records the requests; `Result`, `ListResult`,
  `WrappedListResult`, `BatchResult`, `ErrorBody`, `InstallForm`,
  `UninstallForm`, `AppPageForm` assemble responses in the form the bytes arrive
  in from the portal.
  - `OnError` fills in the **real** HTTP status of the code (`StatusFor`):
    `QUERY_LIMIT_EXCEEDED` — 503, `expired_token` — 401. At 200 the handling of
    these errors cannot be tested, and they are exactly the ones that break
    integrations.
  - `BatchResult` reproduces what naive decoders trip over: an empty section
    renders as `[]` and a non-empty one as `{}`, both inside one envelope.
  - The values in the fixtures are placeholders, taken from the documentation's
    examples: fixtures get committed, and a real token in one would mean leaked
    access.
- **`llms.txt`** — an entry point for an AI agent writing an integration (the
  [llmstxt.org](https://llmstxt.org) standard). The main section: **method names
  and their parameters are not held in the SDK** — the call is universal, which
  is why an agent gets this wrong most often; the file sends it to the official
  Bitrix24 documentation MCP server for them and forbids guessing outright.
  After that: the seven things an agent gets wrong with this SDK specifically,
  and the traps that cost data rather than an error (a batch chain without
  `Halt`, a partial batch failure, a multifield row without an `ID`).
- **`example_test.go`** — the same recipes as in `llms.txt`, but compilable. A
  recipe that stopped compiling is a recipe that would lead an agent into a dead
  end.

- **Reading a result** — four points of friction that surfaced while writing the
  tutorials against the official documentation (each one run against a live
  portal):
  - `ID` — an identifier that decodes both from a JSON number and from a string.
    The portal answers with one or the other, sometimes within one workflow
    (`disk.*` → `"ID": 6687`, `tasks.*` → `"id": "3711"`), so an ordinary `int`
    field breaks on half the API. It suits a struct field as well as a response
    that is itself an identifier. It marshals back as a number.
  - `Unwrap` — strips a single-key wrapper (`{"task": {…}}`, `{"products": […]}`)
    without a struct for the sake of one field. Met in 5 tutorials out of 12.
  - `UnwrapFold` — the same, but ignoring case and underscores, for when the
    portal renames a field between the request and the response
    (`UF_TASK_WEBDAV_FILES` → `ufTaskWebdavFiles`). On an ambiguous match it
    reports "not found" rather than picking at random. `Keys` shows what actually
    came back.
  - `IsEmpty` — an empty field arrives as `null`, `""`, `false`, `[]` or `{}`; a
    numeric `0` does not count as empty.
- **`MultifieldAdd` / `MultifieldSet` / `MultifieldDelete`** — the rows of
  `crm_multifield` (phones, emails). The set of keys in a row decides what the
  server does, and nothing on the wire marks this; rows not mentioned in the
  request are left as they were, so deleting has to be explicit. All three forms
  confirmed against a live portal.
- `.gitattributes` — line-ending normalization. Without it, at
  `core.autocrlf=true` the working copy gets CRLF, and `gofmt -l .` — the very
  check CI runs — complains locally about every file at once.
- **Walking lists** — `Core.Pages` (by the server's cursor) and `Core.Scan` (by
  identifier, for big exports: `start=-1` turns off the row count, so a deep
  page costs what the first one does).
  - `Pager` is a struct with `Next`/`Rows`/`Err`, not an iterator function:
    `Next` returns `false` both at the end of a list and on an error, so the
    error needs a place **after** the loop — otherwise a walk that broke off is
    indistinguishable from one that finished.
  - It knows the families with a non-standard shape: `crm.item.*` (rows under
    `items`, a lowercase `id`), `tasks.task.*` (answers `id`, sorts on `ID`),
    `catalog.product.*`, `user`/`department` (top-level `SORT`/`ORDER`),
    `im.department.colleagues` (consumes `OFFSET`, not `start`). For the rest —
    `WithRowPath`, `WithIDField`, `WithCursorParam`, `WithPageSize`.
  - `ErrCursorStalled` — a method that ignores the cursor answers with a valid
    success forever; without this check a walk would spin at the expense of the
    portal's limits until something else broke.
  - The caller's parameters are not mutated, **nested** maps included: `Scan`
    writes the id boundary into `filter`, and a shallow copy is not enough here.
- **`rest.batch`** — up to 50 calls in one request, for **one** token of the
  **frequency** limit instead of one per command:
  - `Batch` — assembling commands (`Add` with an automatic id, `AddAs` with your
    own), `Core.CallBatch` — running them.
  - `Ref` — the `$result[...]` substitution: one command's result goes into the
    parameters of the next. It refuses to build a placeholder the server would
    read wrongly (a space, a `$`, brackets), because on the server such a
    placeholder **does not produce an error** — the walk stops at the last
    resolved ancestor and substitutes that, which means the wrong thing is
    substituted silently.
  - `Batch.Halt` — stopping at the first failing command. Mandatory for a chain:
    a failed command's `$result` is substituted **as a literal**, and the next
    command runs with a corrupted parameter.
  - `Core.CallBatchChunked` — cuts independent commands at 50 and stitches the
    results back together. Not suitable for chains: `$result` does not survive a
    chunk boundary.
  - `BatchResult` — per-command results, errors and `Next`/`Total`; `Executed`
    tells "it failed" from "it never ran because of Halt".
  - `BatchError` — a batch failure is **partial**: the server answers HTTP 200
    and puts the failures in `result_error`, so the result is returned with the
    error and must not be discarded — re-running the whole batch would
    re-execute the commands that already committed.
  - `MaxBatchCommands`, `ErrBatchLengthExceeded`, `ErrBadRef`.

  A batch longer than 50 commands is not sent, it is rejected: the server
  answers such a batch with a per-command `ERROR_BATCH_LENGTH_EXCEEDED` for
  every command over the limit, and the result looks like a partial success.

  **A batch saves the frequency limit, not the work.** The portal still runs all
  fifty commands, one after another, and still charges their time to the
  **resource-intensity** limit (the `operating` seconds in the response's `time`
  block). That counter is kept **per method**, and a batch is charged on its
  own: a measurement against a live portal showed that after a batch of twenty
  `crm.deal.add` the counter of `crm.deal.add` itself grew by exactly one create
  — the single one that went as a separate call — while the `batch` counter, over
  two consecutive batches of 15 creates, added ≈4 seconds each. A batch moves
  the pressure from one limit to the other; it does not remove it.

  **And a batch takes as long as all of its commands together** — inside **one**
  HTTP request. Measured: 50 `crm.deal.add` — **28.5 seconds** in one request
  (20 commands — 12.0 s, 15 commands — 8.1 s), about 0.6 s per command, the
  commands running sequentially.

  The practical consequence is sharp, and it costs data.
  `http.Client{Timeout: 30s}` cuts the connection **after** the portal has
  created part of the deals. That is an ambiguous failure — the SDK does not
  replay it, and rightly so: a replay would create them a second time — but the
  result is lost, and with it the identifiers of the entities already created. A
  batch of writes is bounded by what it really takes: by the deadline of the
  `ctx` and by an HTTP client timeout above the expected total. The SDK's client
  has no timeout by default, so this only catches code that set one.

  **Commands go to the server in the order they were added, not in alphabetical
  order.** This is not cosmetic: the server executes commands in the order they
  appear in the JSON, and the first implementation put them into a
  `map[string]any`, whose keys `encoding/json` **sorts**. A chained batch could
  then run the consumer before the producer, and `$result[…]` could point at a
  command that had not run yet.

  The failure was masked: the automatic `cmd1…cmd9` sort into the right order,
  but `cmd10` comes before `cmd2`; a named command broke a chain immediately
  (`"address_11" < "cmd1"`). And it is destructive — without `Halt` the server
  does not treat an unresolved `$result` as an error, it substitutes the
  placeholder's text as a literal, and the consumer writes down a string
  assembled out of it.

  Found by running the tutorials against a live portal before the tag was
  published: the chain `crm.contact.add → crm.requisite.add → crm.address.add`
  failed with `ENTITY_ID is not defined or invalid`, because the address went
  first. The order is now held by three tests that capture the request body byte
  for byte — parsing it into a map destroys exactly what is being checked.

### Removed

- **The generated REST method wrappers.** `zz_generated_*.go` (169 methods),
  `methods.list`, the `cmd/sdkgen` generator and `internal/sdkgen` were removed,
  along with the CI step that checked the generated code against the list.

  The reason: every wrapper came down to
  `func(ctx, params any) (json.RawMessage, error)` around `CallJSON` — that is,
  it gave neither compile-time checking of parameters, nor a typed result, nor
  documentation beyond the direct call. Meanwhile it demanded maintenance and
  lagged behind the API by definition: a method released after the SDK was
  unreachable until the list was updated.

  The first version of the SDK declares the universal REST call — through it the
  whole API is available at once. Typed methods will come back later and
  additively, with real parameter and result types.

  **A breaking change** (before `v1.0.0`, and therefore permissible). It was:

  ```go
  res, err := client.CRM().Deal().Add(ctx, params)
  ```

  It is now:

  ```go
  res, err := client.Core().Call(ctx, "crm.deal.add", params)
  ```

  `AppScope.InstallFinish` — a wrapper of the same kind — was removed along with
  them; it is called as
  `client.Core().CallJSON(ctx, "installFinish", params)`.

### Fixed

- `ParseAppRequest` did not find `DOMAIN` and could not build a client. The
  portal splits the application page's data: `DOMAIN`, `PROTOCOL`, `LANG` and
  `APP_SID` arrive in the query string, while the tokens and the remaining
  fields arrive in the request body. Those four fields are now read from the
  query as well, and any credentials still come from the body only: a token
  passed in the URL is ignored. Found against a live portal.
- `AppRequest` gained the fields the portal sends beyond the documented ones:
  `ServerEndpoint`, `ApplicationToken`, `ApplicationScope`, `Placement`,
  `PlacementOptions`. The `ApplicationToken` from the application page makes it
  possible to verify the authenticity of inbound events right away.
- `AppAuth` gained the fields `Expires` (the moment the access token expires)
  and `UserID`, and `OnAppInstallEvent` gained `EventHandlerID`. All three
  arrive in a real ONAPPINSTALL event and are not documented. The event and
  application page fixtures were replaced with ones captured from a live portal.

### Changed

- An error code is now parsed out of responses with a non-2xx status as well.
  The portal sends `QUERY_LIMIT_EXCEEDED` with HTTP 503 and `expired_token` with
  401; the code of such errors used to be lost, which meant the retry on a rate
  limit never fired.
- Secrets no longer reach error texts: the request URL, which holds either the
  webhook code or the `client_secret` and the `refresh_token`, is removed from
  transport errors.
- `injectAuth` no longer appends the token to the caller's map, it copies it;
  struct parameters are now supported in OAuth calls too. The same for
  multipart: `auth` does not reach the caller's parameter map.
- Access to the access token inside the client is synchronized:
  `SetAccessToken` during in-flight requests no longer produces a data race.
- The pause between retries is interrupted when the context is cancelled.
- `oauth`: the authorization server's response status is checked, a response
  that is not JSON (an HTML gateway stub, for instance) produces a clear error
  with a code and a fragment of the body, and the response size is bounded.
- README: the sections on install events and on an application in the interface
  were rewritten around the way that actually parses; sections on pagination,
  automatic token renewal and error handling were added; the OAuth section
  gained the protocol's first step (`AuthorizeURL`); the duplicate sections on
  the generator were merged.
- Package documentation (`doc.go` and `oauth`): an overview of the
  authorization scenarios and of the universal call — what is seen first on
  pkg.go.dev.
- `CONTRIBUTING.md`: the rules of development, style and security, working with
  the generator, and the release order.

### Verified against a live portal

- Pagination: `Total` and `Next` on a list of 501 records, walking every page
  until `Next == nil`.
- Error codes out of responses with a non-2xx status: `insufficient_scope`
  (401), `expired_token` (401), `ERROR_METHOD_NOT_FOUND`.
- Automatic renewal on a genuinely expired token: one renewal, the request
  replayed successfully, the next call requiring no further renewal.
- Refresh token rotation: the second renewal goes through with the new token.
- `expires`, `expires_in`, `user_id`, `client_endpoint` in the authorization
  server's response.
- `VerifyApplicationToken` on a real `application_token`.
- Parsing the application page's data (after the fix above).
- Parsing the ONAPPINSTALL event: the event was received from the portal at a
  public address and parsed in full — the form encoding, the `auth[...]`
  nesting, both tokens, `application_token`, `client_endpoint`. The `expires_in`
  arriving as a string was confirmed.
