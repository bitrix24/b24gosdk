// Package phpq encodes and decodes PHP bracket notation — k[a][0][b]=v — in
// both directions.
//
// It is the wire detail behind exactly two things: the batch `cmd` value, whose
// server side runs parse_str() over a query string, and inbound application
// events, which arrive as application/x-www-form-urlencoded with bracket keys
// (auth[access_token]=…, data[FIELDS][ID]=7405).
//
// # Why not net/url
//
// url.Values is flat. It cannot express fields[PHONE][0][VALUE]=112233, so it
// cannot encode the batch cmd string at all.
//
// url.ParseQuery is worse on the way in, because it does not fail: it SUCCEEDS
// and hands back a flat key literally named "auth[access_token]". A silent
// wrong-shape parse is more dangerous than a loud one — json.Unmarshal at least
// errors — and a silent wrong-shape parse of the event wire is how the SDK this
// replaces dropped the only refresh_token a portal ever sends.
//
// # The decoded tree is tagged, because the wire is ambiguous
//
// Decode returns a Node — a tagged tree of strings, lists and maps — rather than
// a map[string]any, because bracket notation is genuinely ambiguous: k[0]=a&k[1]=b
// is a LIST to PHP and an OBJECT to any JSON-shaped decoder, and the ambiguity is
// unresolvable without a schema. A decoder that guesses is wrong half the time
// and silent about it.
//
// Decode therefore does not guess. It reports what arrived, and the split falls
// exactly where the wire puts it:
//
//	k[]=a&k[]=b     -> KindList, ordered      (the wire carries NO key)
//	k[0]=a&k[1]=b   -> KindMap, keys 0 and 1  (the wire carries the keys "0","1")
//
// The caller, who has the schema, resolves the ambiguity; Node.Kind is how it
// learns which form arrived.
//
// # Every decoded scalar is a string
//
// Form encoding has no type system, and the authoritative PHP dumps quote their
// scalars: 'expires_in' => '3600', 'VERSION' => '1', CLEAN => '1'. The
// integer/timestamp types printed in the documentation tables describe SEMANTICS,
// not encoding. A tree whose leaves are anything but strings would be inventing
// information the wire does not carry.
//
// # Decode is bounded, and the bounds are not decoration
//
// Decode is reachable PRE-AUTHENTICATION from the open internet: an event's
// application_token can only be checked after the payload has been parsed, so
// anyone who learns a handler URL reaches this code. It bounds depth (Limits.MaxDepth,
// default 16) and key count (Limits.MaxKeys, default 10000); a[b][c][d]… is free
// to generate and expensive to parse. Exceeding a bound is an error, never a
// truncation, and the zero Limits means DEFAULTS, never unbounded — a limits
// struct someone forgot to fill in must fail closed.
//
// Body size is NOT bounded here: that bound belongs to the caller holding the
// *http.Request, via http.MaxBytesReader.
//
// The decoder is also fully ITERATIVE. There is no recursion in Decode, in
// splitKey, or in the tree insert, so MaxDepth is a semantic bound rather than a
// guard standing between attacker-controlled input and a stack overflow.
//
// # Errors never carry values
//
// Decode's errors name the offending KEY and never the VALUE, because on this
// wire the values are auth[access_token] and auth[refresh_token]. An error that
// quoted its input would put a live credential into the caller's logs. Keys are
// rendered with %q and clipped, since they are attacker-controlled too.
package phpq

import (
	"errors"
	"strconv"
)

// Sentinel errors. Every error returned by this package wraps exactly one of
// them, so callers match with errors.Is rather than on message text.
var (
	// ErrTooDeep reports nesting past the applicable depth limit: Limits.MaxDepth
	// on the way in, MaxEncodeDepth on the way out. On the way out it in practice
	// means a reference cycle, which is constructible in Go (m["self"] = m).
	ErrTooDeep = errors.New("phpq: bracket nesting too deep")

	// ErrTooManyKeys reports an input carrying more key/value pairs than
	// Limits.MaxKeys.
	ErrTooManyKeys = errors.New("phpq: too many keys")

	// ErrMalformedKey reports a key this package refuses to guess at: unbalanced
	// brackets, a nested '[' inside a segment, trailing text after the final ']',
	// an empty base name, or invalid percent-encoding.
	//
	// PHP's parse_str accepts several of these by silently discarding the parts
	// it does not understand. Silent discard on a pre-auth endpoint is the exact
	// failure mode this package exists to remove, so they are errors here.
	ErrMalformedKey = errors.New("phpq: malformed bracket key")

	// ErrConflict reports one key demanding two incompatible shapes in a single
	// payload — a=1&a[b]=2 (string then map), or k[]=a&k[0]=b (list then map).
	//
	// PHP resolves these by overwriting. Overwriting means choosing, silently,
	// between two attacker-supplied values for something like
	// auth[application_token]; this package refuses instead.
	ErrConflict = errors.New("phpq: conflicting shapes for one key")

	// ErrDuplicateKey reports the same scalar key appearing twice in one payload.
	//
	// PHP takes the last. Bitrix24 never emits a duplicate, so a duplicate here
	// is either corruption or HTTP parameter pollution — a class of attack that
	// works precisely by making two parsers disagree about which copy wins.
	// Refusing is the only answer that cannot disagree with anyone.
	ErrDuplicateKey = errors.New("phpq: duplicate key")

	// ErrUnrepresentableKey reports a key segment containing '[' or ']'.
	//
	// This wire cannot carry one, and neither can PHP. parse_str percent-decodes
	// a key BEFORE it splits it on brackets, so the escaping that protects every
	// other character is undone before the structure is read: filter[x%5D]=v
	// arrives at the server as filter[x]], which parse_str reads as
	// filter['x'] with the stray bracket SILENTLY DISCARDED. There is no
	// spelling, escaped or raw, that survives — the format has no escape
	// mechanism for this one character class.
	//
	// So Encode refuses, for the reason Ref refuses a '$' in a path segment: the
	// only alternative is emitting a key that the server will quietly read as a
	// different key, and the one thing worse than returning an error is returning
	// a wrong string.
	ErrUnrepresentableKey = errors.New("phpq: key segment contains a bracket, which this wire cannot carry")

	// ErrUnsupportedType reports a value Encode cannot render on this wire —
	// a struct, a channel, a func, or a map with non-string keys. Convert with
	// b24.ParamsOf, which round-trips through encoding/json, and encode that.
	ErrUnsupportedType = errors.New("phpq: unsupported value type")

	// ErrNonFiniteFloat reports a NaN or ±Inf value. There is no query-string
	// spelling of them that the server would read back as a number, so emitting
	// one would ship a literal "NaN" as a business field.
	ErrNonFiniteFloat = errors.New("phpq: non-finite float value")
)

// clipKey renders k for an error message: quoted, so that an attacker-controlled
// key cannot inject newlines into a log line, and clipped, so it cannot flood it.
func clipKey(k string) string {
	const max = 64
	if len(k) > max {
		return strconv.Quote(k[:max]) + "…"
	}
	return strconv.Quote(k)
}
