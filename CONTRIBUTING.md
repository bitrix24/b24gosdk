[Русский](CONTRIBUTING.ru.md)

# Developing b24gosdk

## Checks

Everything CI runs has to pass before changes are submitted:

```bash
go build ./...
go vet ./...
gofmt -l .            # the output must be empty
go test -race ./...
```

## Code style

The rules are derived from the SDK's existing code; new code follows them.

- **Standard library only.** There are no external dependencies in `go.mod`, and
  there is no need to add any without a strong reason.
- **Settings travel as option functions**: `Option func(*coreOptions)` in the
  root package, `oauth.Option` in `oauth`.
- **Core accepts `any` and exposes `json.RawMessage` results.** Typed method
  packages model the documented request and the stable parts of the result.
- **Methods are safe on a nil receiver**: a call on a nil value does not panic,
  it returns an error or a zero value.
- **Exported symbols are documented** with a godoc comment.
- **The repository is in English.** Code, godoc comments, `llms.txt`,
  `CHANGELOG.md` and the issue and pull request templates exist in one language,
  and that language is English. Three files — and only these three — also have a
  Russian version beside them: `README.md` / `README.ru.md`, `CONTRIBUTING.md` /
  `CONTRIBUTING.ru.md`, `SECURITY.md` / `SECURITY.ru.md`. Both versions of a
  file change in the same pull request; a change landing in one language only is
  what makes a translation diverge.
- **Error prefixes**: `b24:` — the internal REST layer, `b24gosdk:` — the root
  package, `b24 oauth:` — the `oauth` package.
- The Go version is the one in `go.mod`.

## Typed REST methods

Add typed methods to domain packages and reuse `Core` for the call. Each
method should provide a typed request or explicit arguments and a typed
result. Keep dynamic filters and custom fields representable, and check
the documented response shape with an HTTP fixture. For REST 3.0 methods
with a name shared by an earlier API version, check the URL version before
making the call.

## Security

- `client_secret` lives only in `oauth.Client` and is never handed to the REST
  client.
- Tokens and secrets do not reach logs or error texts. The request URL is
  stripped out of transport errors: it holds either the webhook code or the
  `client_secret` and the `refresh_token`.
- Tokens are not accepted from the query string: the parsers of inbound requests
  read the body only.
- Data that arrived over the network is not substituted into a URL unchecked
  (see the `DOMAIN` check in `app_request.go`).
- Secrets are compared in constant time (`crypto/subtle`).
- The caller's parameters are not modified: the token is added to a copy.

## Branches and commits

- Work happens in separate branches, and changes land through a pull request;
  there are no direct commits to `main`.
- Every pull request: tests for the new behaviour, green CI, an entry in
  `CHANGELOG.md`.
- A commit is one finished task, not one small step. The message is imperative,
  without prefixes, and explains why the change was made.

## Tests

- Tests do not touch the network: HTTP interaction is checked against stubs
  (`net/http/httptest`).
- A test has to catch a break in the behaviour it checks. For concurrency checks
  this matters most: make sure the test fails once the protection it checks is
  removed.

## Versions and releases

- Versions are git tags following [semver](https://semver.org/).
- **After the `v1.0.0` tag the public API cannot be broken**: for a Go module, a
  breaking change requires a new module path (`/v2`). Every decision about the
  shape of the public API is therefore made before that tag.
- Release order: green CI → both scenarios checked against a live portal (a
  webhook and an application) → a `v0.x.y` tag → a shakedown on a real
  application → the `v1.0.0` tag.
- Every tag has a section of its own in `CHANGELOG.md`.
