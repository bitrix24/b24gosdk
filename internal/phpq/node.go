package phpq

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
)

// Kind reports the shape of a Node.
type Kind uint8

const (
	// KindAbsent is the zero Kind and the kind of the zero Node: nothing was
	// there. It is deliberately the zero value, so that a lookup miss and an
	// uninitialised Node read identically instead of one of them panicking.
	KindAbsent Kind = iota
	// KindString is a leaf. Every scalar on this wire is a string.
	KindString
	// KindList is an ordered sequence, produced by the keyless k[] form.
	KindList
	// KindMap is a keyed node preserving wire order, produced by every named
	// segment — including a numeric one, k[0], which the wire spelled out.
	KindMap
)

// String returns the kind's name.
func (k Kind) String() string {
	switch k {
	case KindAbsent:
		return "absent"
	case KindString:
		return "string"
	case KindList:
		return "list"
	case KindMap:
		return "map"
	}
	return "kind(" + strconv.Itoa(int(k)) + ")"
}

// Node is one node of a decoded PHP-bracket tree.
//
// A Node is an immutable view. It is one word wide, its zero value is a valid
// KindAbsent node, and every method is safe on it — so a caller can chain
// lookups without a nil check at each step and get KindAbsent at the end rather
// than a panic in the middle.
//
// Nothing in this package mutates a Node after Decode or NewNode returns it, and
// the accessors that hand back slices hand back copies, so a Node may be read
// from several goroutines at once.
type Node struct{ n *node }

// node is the mutable representation, reachable only while building.
type node struct {
	kind Kind
	str  string
	list []*node
	keys []string // map keys in wire order
	kids map[string]*node
}

// Kind reports the node's shape. The zero Node reports KindAbsent.
func (v Node) Kind() Kind {
	if v.n == nil {
		return KindAbsent
	}
	return v.n.kind
}

// Str returns the node's string content, and whether it is in fact a string.
//
// It reports ok=false for a list, a map or an absent node instead of returning
// "", so that "the field is missing" cannot be mistaken for "the field is empty"
// — a distinction the event wire makes and every auth block depends on.
func (v Node) Str() (string, bool) {
	if v.n == nil || v.n.kind != KindString {
		return "", false
	}
	return v.n.str, true
}

// Len returns the number of elements in a list or entries in a map, and 0 for
// anything else.
func (v Node) Len() int {
	if v.n == nil {
		return 0
	}
	switch v.n.kind {
	case KindList:
		return len(v.n.list)
	case KindMap:
		return len(v.n.keys)
	}
	return 0
}

// Keys returns a map node's keys in wire order, or nil for any other kind.
//
// The result is a fresh slice: sorting or truncating it cannot reach the tree.
func (v Node) Keys() []string {
	if v.n == nil || v.n.kind != KindMap {
		return nil
	}
	return slices.Clone(v.n.keys)
}

// List returns a list node's elements in order, and whether it is in fact a list.
//
// It reports ok=false for k[0]=a&k[1]=b, which is a map here: that payload wrote
// its keys on the wire, and turning it back into a list would be the guess this
// package refuses to make. Read it with Keys and Child.
//
// The result is a fresh slice.
func (v Node) List() ([]Node, bool) {
	if v.n == nil || v.n.kind != KindList {
		return nil, false
	}
	out := make([]Node, len(v.n.list))
	for i, e := range v.n.list {
		out[i] = Node{n: e}
	}
	return out, true
}

// Child returns the direct child of a map node under key, or of a list node at
// the decimal index key.
//
// Indexing a list by a decimal string is not the decoder guessing — the caller
// has a schema and is asking for a position — so Child("0") reaches both
// k[]=a and k[0]=a with the same path.
func (v Node) Child(key string) (Node, bool) {
	if v.n == nil {
		return Node{}, false
	}
	switch v.n.kind {
	case KindMap:
		c, ok := v.n.kids[key]
		if !ok {
			return Node{}, false
		}
		return Node{n: c}, true
	case KindList:
		i, err := strconv.Atoi(key)
		if err != nil || i < 0 || i >= len(v.n.list) {
			return Node{}, false
		}
		return Node{n: v.n.list[i]}, true
	}
	return Node{}, false
}

// Lookup walks path from v and returns the node found there.
//
// An empty path returns v itself. A miss at any step returns the zero Node and
// false, never a panic.
func (v Node) Lookup(path ...string) (Node, bool) {
	cur := v
	for _, p := range path {
		c, ok := cur.Child(p)
		if !ok {
			return Node{}, false
		}
		cur = c
	}
	if cur.n == nil {
		return Node{}, false
	}
	return cur, true
}

// Get returns the string at path, and whether a string is what is there.
//
// It is Lookup followed by Str, which is the shape of nearly every read of this
// tree: Get("auth", "access_token").
func (v Node) Get(path ...string) (string, bool) {
	n, ok := v.Lookup(path...)
	if !ok {
		return "", false
	}
	return n.Str()
}

// MaxEncodeDepth caps the nesting Encode and NewNode will walk.
//
// It exists because the value being walked belongs to the CALLER, and a
// self-referential map is constructible in Go (m["self"] = m). Without the cap
// the alternative is a stack overflow inside the SDK on caller data. It matches
// the cap on b24.Params.Clone so that cloning a value and encoding it agree
// about what is too deep.
const MaxEncodeDepth = 32

// NewNode builds a Node from a nested Go value, for fixtures, fakes and tests.
//
// It accepts what the wire can carry and nothing more: maps keyed by string,
// slices, and scalars. Every scalar is rendered to a string by the same rules
// Encode uses (bool -> "1"/"0", nil -> ""), because a tree whose leaves were not
// strings could not have come off this wire.
//
// A []any or []string becomes a KindList, matching the k[] form. A map becomes a
// KindMap. To build the k[0]=a&k[1]=b shape — a map with numeric keys — pass a
// map with the keys "0" and "1".
func NewNode(v any) (Node, error) {
	n, err := buildNode(v, 1)
	if err != nil {
		return Node{}, err
	}
	return Node{n: n}, nil
}

func buildNode(v any, depth int) (*node, error) {
	if depth > MaxEncodeDepth {
		return nil, fmt.Errorf("%w: over %d levels (cycle?)", ErrTooDeep, MaxEncodeDepth)
	}

	switch t := v.(type) {
	case Node:
		if t.n == nil {
			return &node{kind: KindString}, nil
		}
		return t.n, nil
	case map[string]any:
		return buildMap(mapKeysAny(t), func(k string) any { return t[k] }, depth)
	case map[string]string:
		return buildMap(mapKeysString(t), func(k string) any { return t[k] }, depth)
	case []any:
		return buildList(len(t), func(i int) any { return t[i] }, depth)
	case []string:
		return buildList(len(t), func(i int) any { return t[i] }, depth)
	}

	if s, ok, err := formatScalar(v); err != nil {
		return nil, err
	} else if ok {
		return &node{kind: KindString, str: s}, nil
	}

	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface:
		if rv.IsNil() {
			return &node{kind: KindString}, nil
		}
		return buildNode(rv.Elem().Interface(), depth)

	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return nil, fmt.Errorf("%w: map keyed by %s", ErrUnsupportedType, rv.Type().Key())
		}
		keys := reflectMapKeys(rv)
		return buildMap(keys, func(k string) any {
			return rv.MapIndex(reflect.ValueOf(k).Convert(rv.Type().Key())).Interface()
		}, depth)

	case reflect.Slice, reflect.Array:
		// A named []byte is bytes, not a list — the same rule Encode applies.
		if isByteSlice(rv) {
			return &node{kind: KindString, str: string(rv.Bytes())}, nil
		}
		return buildList(rv.Len(), func(i int) any { return rv.Index(i).Interface() }, depth)
	}

	// Named scalar types, through the same helper Encode uses.
	if s, ok, err := reflectScalar(rv); err != nil {
		return nil, err
	} else if ok {
		return &node{kind: KindString, str: s}, nil
	}

	return nil, fmt.Errorf("%w: %T", ErrUnsupportedType, v)
}

func buildMap(keys []string, get func(string) any, depth int) (*node, error) {
	n := &node{kind: KindMap, kids: make(map[string]*node, len(keys)), keys: keys}
	for _, k := range keys {
		c, err := buildNode(get(k), depth+1)
		if err != nil {
			return nil, err
		}
		n.kids[k] = c
	}
	return n, nil
}

func buildList(count int, get func(int) any, depth int) (*node, error) {
	n := &node{kind: KindList, list: make([]*node, 0, count)}
	for i := 0; i < count; i++ {
		c, err := buildNode(get(i), depth+1)
		if err != nil {
			return nil, err
		}
		n.list = append(n.list, c)
	}
	return n, nil
}

// mapKeysAny returns m's keys sorted, so that a Go map's random iteration order
// cannot leak into a tree that is compared in tests.
func mapKeysAny(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func mapKeysString(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func reflectMapKeys(rv reflect.Value) []string {
	keys := make([]string, 0, rv.Len())
	for _, k := range rv.MapKeys() {
		keys = append(keys, k.String())
	}
	slices.Sort(keys)
	return keys
}
