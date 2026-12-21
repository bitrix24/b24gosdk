package b24gosdk

// In classic REST (/rest/), crm_multifield is the shape CRM uses for phones, emails, messengers and web
// links: a LIST of rows, each {ID, TYPE_ID, VALUE, VALUE_TYPE}. Which keys a row
// carries decides what the server does with it, and nothing in the wire format
// announces that — the same list means "add", "change" or "delete" depending on
// whether ID is present and what VALUE holds.
//
// Three rules govern it, and getting any of them wrong loses customer contact
// details rather than returning an error:
//
//  1. A row WITHOUT ID is an ADD. Sending an existing phone again without its ID
//     appends a duplicate instead of updating it.
//  2. A row WITH ID addresses that existing row.
//  3. Rows you do not mention are LEFT ALONE. There is no "replace the whole
//     list" form, so removing a phone needs an explicit delete row — sending a
//     shorter list does nothing.
//
// The constructors below name the three operations, so the intent is visible at
// the call site instead of living in which keys a map literal happens to carry.
// All three were exercised against a live portal.

// MultifieldAdd builds a classic REST (/rest/) row that ADDS a new value.
//
// valueType is the subtype Bitrix24 shows next to the value — "WORK", "MOBILE",
// "HOME" for phones, "WORK", "HOME" for emails. An empty valueType is omitted,
// which lets the portal apply its own default.
//
//	client.Core().Call(ctx, "crm.contact.update", map[string]any{
//		"id": contactID,
//		"fields": map[string]any{
//			"PHONE": []map[string]any{
//				b24gosdk.MultifieldAdd("+7 900 000-00-00", "MOBILE"),
//			},
//		},
//	})
//
// Because a row without an ID always adds, calling this for a value that already
// exists creates a duplicate. Use MultifieldSet with the existing row's ID to
// change a value in place.
func MultifieldAdd(value, valueType string) map[string]any {
	row := map[string]any{"VALUE": value}
	if valueType != "" {
		row["VALUE_TYPE"] = valueType
	}
	return row
}

// MultifieldSet builds a classic REST (/rest/) row that CHANGES an existing value.
//
// id is the row's ID as the portal returned it — read it back from the entity
// (crm.contact.get answers PHONE as a list of rows carrying ID), never guess it.
// An id that does not belong to the entity is ignored silently.
func MultifieldSet(id ID, value string) map[string]any {
	return map[string]any{"ID": id, "VALUE": value}
}

// MultifieldDelete builds a classic REST (/rest/) row that REMOVES an existing value.
//
// Deleting has to be explicit: rows absent from the list are preserved, so a
// shorter list does not delete anything.
//
// The portal accepts two spellings — {ID, "DELETE": "Y"} and {ID, "VALUE": ""} —
// and both were confirmed against a live portal. This constructor emits the
// explicit DELETE form, because an empty VALUE is indistinguishable from a
// caller who meant to blank the field and reads as a bug at the call site.
func MultifieldDelete(id ID) map[string]any {
	return map[string]any{"ID": id, "DELETE": "Y"}
}
