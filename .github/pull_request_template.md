<!--
No secrets in here: a webhook path and a token are full access to a portal.
Use placeholder values in examples and tests (see b24test.AuthFixture).
-->

## What and why

<!-- What changes — and above all, WHY. In this SDK it is customary to explain
     what breaks without the change: the comments and the commit messages are
     written that way. -->

## Checks

- [ ] `go build ./...`
- [ ] `go vet ./...`
- [ ] `gofmt -l .` — the output is empty
- [ ] `go test -race ./...`

## Compatibility

- [ ] The change is additive: existing signatures are untouched

<!-- If a signature does change after all, describe here why, and what the
     people already using the old one should do. -->

## Tests

<!-- Tests check BEHAVIOUR, not shape, and their comments explain why the test
     exists and what breaks without it. If the behaviour is only visible on the
     wire, capture the request as it is: parsing it into a map[string]any
     destroys, for instance, the order of the keys.

     If the behaviour was checked against a live portal, say so: that is the one
     check fixtures do not replace. -->
