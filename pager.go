package b24gosdk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/bitrix24/b24gosdk/internal/rest"
)

// DefaultPageSize is how many rows a list method returns per page. It is fixed
// by the server, not by the SDK: asking for a different size does nothing.
const DefaultPageSize = 50

// ErrCursorStalled is returned when a walk asks for the next page and the server
// answers with the same page again.
//
// It matters because the failure is otherwise SILENT: the method answers a valid
// success forever, and the loop spends the customer's rate limit until something
// else breaks. The two known causes are a method that consumes a differently
// named cursor (see WithCursorParam) and a Scan over a method that ignores the
// generated id filter.
var ErrCursorStalled = errors.New("b24gosdk: the cursor did not move")

// ErrNoRows is returned when a page carries no row array where one was expected.
var ErrNoRows = errors.New("b24gosdk: no row array in result")

// ErrV3WalkUnsupported is returned by Pages and Scan when the client addresses
// REST 3.0. Page through v3 with Core.Call and its pagination parameter.
//
// # Why a refusal rather than a best effort
//
// Because the best effort loses data quietly. Both walks are built on the v1
// cursor protocol — send `start`, read back `next`, stop once `next` is gone —
// and v3 implements none of it: it paginates on pagination{page,limit,offset},
// ignores `start`, and answers with neither `next` nor `total`. Measured on a
// live portal: Pages over tasks.task.list on a v3 URL read the first page, found
// no `next`, and reported a FINISHED walk, Err() == nil, after 2 rows out of the
// 423 the portal held. A partial export that looks complete is the one failure a
// walk must never have. Scan happens to fail loudly instead — it sends a v1
// filter that v3 rejects — but a walk whose safety depends on which method it
// was pointed at is not a guarantee.
var ErrV3WalkUnsupported = errors.New("b24gosdk: Pages and Scan work with REST v1 only; REST 3.0 paginates with the pagination parameter and returns no next cursor")

// Pager walks a list method page by page.
//
// It is a struct with Next/Rows/Err rather than an iterator function, so an
// error has somewhere to surface AFTER the loop instead of ending it silently:
//
//	p, err := client.Core().Pages("crm.deal.list", params)
//	if err != nil {
//		return err
//	}
//	for p.Next(ctx) {
//		for _, row := range p.Rows() {
//			...
//		}
//	}
//	return p.Err()   // ALWAYS check this: a walk that stops early stops quietly
//
// Take is the same walk bounded by a row count, for when the answer is "the
// first n" rather than "all of them".
//
// A Pager is NOT safe for concurrent use.
type Pager struct {
	core   *Core
	method string
	params map[string]any
	mode   pageMode

	rowPath    []string
	hasRowPath bool
	reqIDField string
	resIDField string
	cursorName string
	orderStyle orderStyle
	descending bool
	pageSize   int
	callOpts   []CallOption

	start     int
	lastID    string
	hasCursor bool

	page *CallResult
	rows []json.RawMessage
	// pending holds rows that have been FETCHED but not yet handed over, which
	// is what Take leaves behind when it stops in the middle of a page. They are
	// handed over by the next Take or Next, so stopping early costs no rows and
	// no extra request.
	pending []json.RawMessage
	count   int
	done    bool
	err     error
}

type pageMode uint8

const (
	modeOffset pageMode = iota
	modeScan
)

type orderStyle uint8

const (
	// orderNested is order:{ID:"ASC"} — what most list methods take.
	orderNested orderStyle = iota
	// orderTop is SORT/ORDER as two top-level parameters, which user.get and
	// department.get take instead; they ignore order:{}.
	orderTop
)

// PageOption configures a walk.
type PageOption func(*Pager)

// WithRowPath pins where the rows live inside `result`.
//
// Needed when a method wraps its rows in a key the SDK does not know about.
// Without it the walk descends through single-key objects until it finds an
// array, which covers the common shapes but is deliberately not a guess when the
// object has several keys.
func WithRowPath(path ...string) PageOption {
	return func(p *Pager) { p.rowPath, p.hasRowPath = append([]string(nil), path...), true }
}

// WithIDField sets the id field, separately for the request and the response.
//
// Two names, because some methods use two: tasks.task.list RETURNS "id" but
// SORTS AND FILTERS BY "ID". Passing one name for both silently produces a walk
// that never advances.
func WithIDField(request, response string) PageOption {
	return func(p *Pager) { p.reqIDField, p.resIDField = request, response }
}

// WithCursorParam renames the offset parameter for a method that does not read
// `start`.
//
// im.department.colleagues returns `next` but consumes OFFSET: writing start
// into it is a no-op, so the server answers page 1 and next:50 again, forever,
// on the customer's quota. Without this option the walk hits ErrCursorStalled
// rather than looping.
func WithCursorParam(name string) PageOption {
	return func(p *Pager) { p.cursorName = name }
}

// WithDescending walks the list from the end: newest id first.
//
// # Why an option, and not just order in the params
//
// In Pages it is indeed only sugar: the walk follows the server's own cursor, so
// direction is nothing but the order parameter, and this option writes
// order {ID: "DESC"} for you (or the top-level SORT/ORDER pair, for the methods
// that take that instead).
//
// In Scan it is not sugar, because a descending scan has TWO halves and writing
// one without the other is silently wrong. Scan pages by id: it orders by id and
// filters on the last id it saw. Ascending that pair is order ASC + filter >id.
// Reversing only the order gives order DESC + filter >id — which asks for rows
// ABOVE the newest one already seen, so the walk returns an empty page and stops
// at the end of page one, reporting a complete list that is missing everything.
// This option flips both: order DESC and filter <id.
//
// The direction does not change what a walk costs or when it ends; it changes
// which end it starts from, which is what a "most recent first" export wants.
func WithDescending() PageOption {
	return func(p *Pager) { p.descending = true }
}

// WithPageSize tells Scan how many rows a page holds, when a method departs from
// DefaultPageSize. It does not ask the server for a different size — nothing
// can — it only tells Scan how to recognise the last page.
func WithPageSize(n int) PageOption {
	return func(p *Pager) {
		if n > 0 {
			p.pageSize = n
		}
	}
}

// WithCallOptions applies CallOptions to every request the walk makes.
//
// A walk issues one call per page and gives the caller no way to reach those
// calls, so anything expressed as a CallOption is otherwise unreachable inside
// it. The one that matters today is WithTimeout: a walk takes a single ctx for
// the whole loop, so without this the only choice is a deadline on the entire
// export or no bound at all on a page that stalls.
//
//	pager, err := client.Core().Scan("crm.deal.list", nil,
//		b24gosdk.WithCallOptions(b24gosdk.WithTimeout(30*time.Second)))
//
// A walk stays idempotent whatever is passed here: it applies WithIdempotent
// first, and no option withdraws it. Paging is a read, and a page abandoned
// after a dropped connection would end a 200-page scan the caller cannot resume.
func WithCallOptions(opts ...CallOption) PageOption {
	return func(p *Pager) { p.callOpts = append(p.callOpts, opts...) }
}

// Pages walks a list method with the server's own cursor: it sends `start` and
// echoes back the `next` the server returned, until the server stops returning
// one.
//
// This is the right walk for a few pages. For tens of thousands of rows use Scan:
// offset paging makes the server count past every skipped row, so the last pages
// of a large list get slower and slower.
//
// REST v1 only: on a v3 client it returns ErrV3WalkUnsupported.
func (c *Core) Pages(method string, params any, opts ...PageOption) (*Pager, error) {
	return c.newPager(method, params, modeOffset, opts)
}

// Scan walks a large list by ID instead of by offset.
//
// It sends start=-1 (which turns OFF the server's row count), orders by id and
// filters on the last id seen, so every page costs the same regardless of how
// deep it is. This is the method Bitrix24 documents for exporting big lists.
// The walk runs oldest first unless WithDescending reverses it.
//
// It requires a method that sorts and filters by an id field. Where the id is
// not spelled "ID" both ways, pass WithIDField.
//
// REST v1 only: on a v3 client it returns ErrV3WalkUnsupported.
func (c *Core) Scan(method string, params any, opts ...PageOption) (*Pager, error) {
	return c.newPager(method, params, modeScan, opts)
}

func (c *Core) newPager(method string, params any, mode pageMode, opts []PageOption) (*Pager, error) {
	if c == nil || c.client == nil {
		return nil, errors.New("b24gosdk: core is nil")
	}
	if strings.TrimSpace(method) == "" {
		return nil, errors.New("b24gosdk: empty method name")
	}
	if rest.IsV3(c.BaseURL()) {
		return nil, fmt.Errorf("b24gosdk: %s: %w", method, ErrV3WalkUnsupported)
	}
	m, err := paramsAsMap(params)
	if err != nil {
		return nil, fmt.Errorf("b24gosdk: %s: %w", method, err)
	}

	p := &Pager{
		core:       c,
		method:     method,
		params:     deepCloneMap(m), // the caller's map is never written to
		mode:       mode,
		reqIDField: "ID",
		resIDField: "ID",
		cursorName: "start",
		pageSize:   DefaultPageSize,
	}
	applyQuirks(p, method)
	for _, o := range opts {
		o(p)
	}
	return p, nil
}

// Next fetches the following page. It reports false at the end of the list and
// on error; check Err after the loop to tell those apart.
//
// It requests nothing while rows a Take left behind are still waiting: those
// rows are the next rows, and they are handed over first.
func (p *Pager) Next(ctx context.Context) bool {
	if len(p.pending) == 0 {
		if p.err != nil || p.done {
			return false
		}
		if !p.fetch(ctx) {
			return false
		}
	}
	p.deliver(len(p.pending))
	return true
}

// Take walks until it holds n rows, and stops there.
//
// # Why this exists rather than a break inside the loop
//
// The obvious way to write "the 45 newest deals" wastes a request, silently:
//
//	for p.Next(ctx) {                       // <- the 46th row is on page 1,
//		for _, row := range p.Rows() {      //    but the loop asks for page 2
//			if len(taken) == want { break } //    before it re-tests this
//			taken = append(taken, row)
//		}
//	}
//
// The inner break leaves the OUTER condition to be evaluated again, and that
// condition is a call to the portal. It compiles, it looks right, it returns the
// right rows, and it spends a rate-limit token on a page nobody reads. The form
// that does not is the bound in the loop header — for len(taken) < want &&
// p.Next(ctx) — which one has to know. Take is that, packaged:
//
//	rows, err := p.Take(ctx, 45)
//
// Take returns fewer than n rows only at the end of the list or on error, and
// the error is returned ALONGSIDE the rows it did collect: a walk that failed on
// page three still read pages one and two, and throwing them away only buys the
// caller a second trip over the same rows.
//
// Rows fetched but not returned are kept, so a Take that stops in the middle of
// a page costs neither those rows nor another request: the next Take or Next
// hands them over without going to the portal. Take and Next therefore mix
// freely — Take the first n, then walk the rest.
//
// n <= 0 returns nothing and asks the portal for nothing.
//
// # A page that adds nothing ends the take
//
// If a page comes back with no rows while the server still reports more, Take
// stops with ErrCursorStalled instead of asking again. Next hands that page
// back and lets the caller decide, because the caller owns that loop; inside
// Take there is no loop to break out of, so an endless supply of empty pages
// would spend the customer's rate limit with nothing able to stop it. Use Next
// for a list that really does answer with empty pages.
func (p *Pager) Take(ctx context.Context, n int) ([]json.RawMessage, error) {
	if n <= 0 {
		p.rows = nil
		return nil, p.err
	}
	out := make([]json.RawMessage, 0, n)
	for len(out) < n {
		if len(p.pending) == 0 {
			if p.err != nil || p.done {
				break
			}
			if !p.fetch(ctx) {
				break
			}
			if len(p.pending) == 0 && !p.done {
				p.err = fmt.Errorf("b24gosdk: Take(%s): %w: the page held no rows while the server still reported more; walk it with Next, which hands an empty page back instead of asking again",
					p.method, ErrCursorStalled)
				break
			}
		}
		out = append(out, p.deliver(min(n-len(out), len(p.pending)))...)
	}
	p.rows = out
	return out, p.err
}

// fetch reads ONE page into pending, or records why it could not.
func (p *Pager) fetch(ctx context.Context) bool {
	params, err := p.pageParams()
	if err != nil {
		p.err = err
		return false
	}
	res, err := p.core.Call(ctx, p.method, params, p.callOptions()...)
	if err != nil {
		p.err = err
		return false
	}
	rows, ok := findRows(res.Result, p.rowPath, p.hasRowPath)
	if !ok {
		p.err = fmt.Errorf("b24gosdk: %s: %w%s", p.method, ErrNoRows, p.pathNote())
		return false
	}
	// The cursor follows what was FETCHED, not what was handed over. A Take that
	// stopped at row 45 of a page of 50 must not make the next page start at 45:
	// rows 46-50 are already in hand, and asking for them again would deliver
	// them twice.
	if err := p.advance(res, rows); err != nil {
		p.err = err
		return false
	}
	p.page, p.pending = res, rows
	return true
}

// deliver hands the first n pending rows to the caller and counts them.
func (p *Pager) deliver(n int) []json.RawMessage {
	// A full slice expression, so a caller appending to what it was given cannot
	// write over the rows still waiting behind it.
	out := p.pending[:n:n]
	p.pending = p.pending[n:]
	p.rows = out
	p.count += n
	return out
}

// callOptions is what every page request is sent with.
//
// WithIdempotent comes FIRST and unconditionally: a list walk is a read, so a
// page may be replayed after an ambiguous failure, and without it one dropped
// connection at page 40 abandons a 200-page scan the caller has no way to
// resume. The caller's options are appended, which lets them add to the walk
// but not take that away.
func (p *Pager) callOptions() []CallOption {
	if len(p.callOpts) == 0 {
		return []CallOption{WithIdempotent()}
	}
	out := make([]CallOption, 0, len(p.callOpts)+1)
	out = append(out, WithIdempotent())
	return append(out, p.callOpts...)
}

// pageParams builds the parameters for the next request in a map the SDK owns.
func (p *Pager) pageParams() (map[string]any, error) {
	out := deepCloneMap(p.params)

	if p.mode == modeScan {
		out["start"] = -1 // turns off the row count, which is the point of Scan
		p.applyOrder(out, p.direction())
		if p.hasCursor {
			f, _ := out["filter"].(map[string]any)
			if f == nil {
				f = map[string]any{}
				out["filter"] = f
			}
			// The bound must match the order. Paired the other way the filter
			// asks for rows the walk has already passed, and the walk ends one
			// page in while reporting success.
			f[p.bound()+p.reqIDField] = p.lastID
		}
		return out, nil
	}

	if p.descending {
		p.applyOrder(out, p.direction())
	}
	if p.start > 0 {
		out[p.cursorName] = p.start
	}
	return out, nil
}

// direction is the sort order of the walk, and bound is the filter comparison
// that goes with it. They are always read together.
func (p *Pager) direction() string {
	if p.descending {
		return "DESC"
	}
	return "ASC"
}

func (p *Pager) bound() string {
	if p.descending {
		return "<"
	}
	return ">"
}

func (p *Pager) applyOrder(out map[string]any, dir string) {
	if p.orderStyle == orderTop {
		out["ORDER"] = dir
		out["SORT"] = p.reqIDField
		return
	}
	out["order"] = map[string]any{p.reqIDField: dir}
}

// advance moves the cursor, or refuses to.
//
// Both modes end in the same question — did the cursor actually move? — because
// both have the same silent failure: a method that ignores what we sent answers
// with a valid success forever, on the customer's quota.
func (p *Pager) advance(res *CallResult, rows []json.RawMessage) error {
	if p.mode == modeScan {
		// Both halves matter. Bitrix24's own PHP sample implements only the
		// len == 0 half and pays a wasted round trip against the rate limiter at
		// the end of every export.
		if len(rows) == 0 || len(rows) < p.pageSize {
			p.done = true
			return nil
		}
		id, err := p.boundaryID(rows)
		if err != nil {
			return err
		}
		if p.hasCursor && id == p.lastID {
			return fmt.Errorf("b24gosdk: Scan(%s): %w: the last row's %s is still %s after filtering on %s%s; the method ignored the generated filter",
				p.method, ErrCursorStalled, p.resIDField, id, p.bound(), p.reqIDField)
		}
		p.lastID, p.hasCursor = id, true
		return nil
	}

	// The ABSENCE of `next` is the end of the list — never a zero value, because
	// next:0 is a legitimate first-page offset.
	if res.Next == nil {
		p.done = true
		return nil
	}
	if *res.Next == p.start && p.start != 0 {
		return fmt.Errorf("b24gosdk: Pages(%s): %w: the server returned next=%d again after being asked for it; the method may consume a different cursor parameter (see WithCursorParam)",
			p.method, ErrCursorStalled, *res.Next)
	}
	p.start = *res.Next
	return nil
}

// boundaryID reads the id of the last row, which becomes the next filter bound.
func (p *Pager) boundaryID(rows []json.RawMessage) (string, error) {
	last := rows[len(rows)-1]
	raw, ok := fieldOf(last, p.resIDField)
	if !ok {
		return "", fmt.Errorf("b24gosdk: Scan(%s): the last row has no %q field, so there is nothing to page by; pass WithIDField with the name this method returns",
			p.method, p.resIDField)
	}
	// An id arrives as a number or as a quoted number depending on the family;
	// the filter takes either, so it travels as the text the server sent.
	return strings.Trim(string(raw), `"`), nil
}

func (p *Pager) pathNote() string {
	if !p.hasRowPath {
		return "; the result is not an array and does not descend to one — pin it with WithRowPath"
	}
	return " at [" + strings.Join(p.rowPath, "][") + "]"
}

// Rows returns the rows handed over by the last Next — or by the last Take,
// which may have collected them from more than one page.
func (p *Pager) Rows() []json.RawMessage { return p.rows }

// Page returns the whole envelope of the page last FETCHED, for Total and Time.
//
// After a Take that stopped mid-page this is still that page: the rows waiting
// behind the ones handed over came from it.
func (p *Pager) Page() *CallResult { return p.page }

// Count reports how many rows the walk has HANDED OVER: the rows returned by
// Next and Take, and not the rows still waiting inside a page Take stopped in.
//
// # What it cannot count
//
// It cannot count what your loop did with them. Next hands over a whole page, so
// a break inside the inner range leaves Count reporting the page — 50, when 45
// were used — because nothing about that break reaches the Pager. If the number
// that matters is "how many rows do I have", take them with Take, which stops
// where you asked and counts what it gave you.
func (p *Pager) Count() int { return p.count }

// Err returns the error that stopped the walk, if any.
//
// ALWAYS check it after the loop. Next reports false both at the end of the list
// and on failure, so a walk that broke halfway looks exactly like a walk that
// finished.
func (p *Pager) Err() error { return p.err }

// findRows locates the row array inside a result.
//
// With a path it walks exactly that path. Without one it descends through
// SINGLE-KEY objects until an array appears, which is what makes
// crm.item.list ({"items":[…]}) and tasks.task.list ({"tasks":[…]}) work with no
// configuration, while a multi-key object is refused rather than guessed at.
func findRows(raw json.RawMessage, path []string, hasPath bool) ([]json.RawMessage, bool) {
	cur := raw
	if hasPath {
		for _, k := range path {
			v, ok := fieldOf(cur, k)
			if !ok {
				return nil, false
			}
			cur = v
		}
		return asRows(cur)
	}
	for i := 0; i < 8; i++ { // a bound, so a pathological shape cannot spin
		if rows, ok := asRows(cur); ok {
			return rows, true
		}
		m, ok := objectMap(cur)
		if !ok || len(m) != 1 {
			return nil, false
		}
		for _, v := range m {
			cur = v
		}
	}
	return nil, false
}

func asRows(raw json.RawMessage) ([]json.RawMessage, bool) {
	s := strings.TrimSpace(string(raw))
	// An empty list is spelled [] or, when PHP had nothing to encode, null.
	if s == "" || s == "null" {
		return nil, true
	}
	if s[0] != '[' {
		return nil, false
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, false
	}
	return rows, true
}

// methodQuirks lists the families that depart from the default shape.
//
// A family absent here is NOT thereby known to be plain — it is only unverified.
// Every row was confirmed against a live portal.
var methodQuirks = map[string]func(*Pager){
	// Lowercase ids AND rows under [items]. Both, or the walk finds nothing.
	"crm.item": func(p *Pager) {
		p.reqIDField, p.resIDField = "id", "id"
		p.rowPath, p.hasRowPath = []string{"items"}, true
	},
	"crm.type":              func(p *Pager) { p.reqIDField, p.resIDField = "id", "id" },
	"crm.automatedsolution": func(p *Pager) { p.reqIDField, p.resIDField = "id", "id" },

	// Catalog spells every field lowercase and wraps rows in [products].
	"catalog.product": func(p *Pager) {
		p.reqIDField, p.resIDField = "id", "id"
		p.rowPath, p.hasRowPath = []string{"products"}, true
	},

	// RETURNS "id", SORTS AND FILTERS BY "ID" — the row WithIDField exists for.
	"tasks.task": func(p *Pager) {
		p.reqIDField, p.resIDField = "ID", "id"
		p.rowPath, p.hasRowPath = []string{"tasks"}, true
	},

	// Take SORT/ORDER as top-level parameters and ignore order:{}.
	"user":       func(p *Pager) { p.orderStyle = orderTop },
	"department": func(p *Pager) { p.orderStyle = orderTop },

	// Returns `next` but consumes OFFSET. This row is why WithCursorParam exists.
	"im.department.colleagues": func(p *Pager) { p.cursorName = "OFFSET" },
}

// applyQuirks resolves a method to its family by walking UP the dotted name:
// crm.item.list -> crm.item -> crm -> (default).
func applyQuirks(p *Pager, method string) {
	name := strings.ToLower(method)
	for {
		if fn, ok := methodQuirks[name]; ok {
			fn(p)
			return
		}
		i := strings.LastIndex(name, ".")
		if i < 0 {
			return
		}
		name = name[:i]
	}
}

// deepCloneMap copies a map and everything reachable through it.
//
// A shallow copy is not enough: Scan writes the id bound into params["filter"],
// and a shallow copy leaves that inner map shared with the caller — so the walk
// would mutate the caller's data, and two concurrent walks over the same params
// would race on one map.
func deepCloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = deepCloneValue(v, 0)
	}
	return out
}

func deepCloneValue(v any, depth int) any {
	if depth > 32 { // a self-referential map is constructible in Go
		return v
	}
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, vv := range t {
			out[k] = deepCloneValue(vv, depth+1)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, vv := range t {
			out[i] = deepCloneValue(vv, depth+1)
		}
		return out
	default:
		return v
	}
}

// objectMap decodes a JSON object, or reports that the value is not one.
func objectMap(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s[0] != '{' {
		return nil, false
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, false
	}
	return m, true
}

// fieldOf reads one field of a JSON object.
func fieldOf(raw json.RawMessage, key string) (json.RawMessage, bool) {
	m, ok := objectMap(raw)
	if !ok {
		return nil, false
	}
	v, ok := m[key]
	return v, ok
}
