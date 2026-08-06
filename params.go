package b24gosdk

// Params is the parameter map of a REST call: field names to values.
//
// # Why this exists
//
// Bitrix24 parameters nest — a filter inside a list call, a fields object inside
// an add, an address object inside a requisite — and every level of that nesting
// is another map[string]any spelled out in full:
//
//	params := map[string]any{
//		"fields": map[string]any{
//			"TITLE": "New deal",
//			"UF_CRM_ADDRESS": map[string]any{"ADDRESS_1": "…", "CITY": "…"},
//		},
//	}
//
// Params says the same thing in a third of the width, which is what makes a
// nested literal readable at a glance:
//
//	params := b24gosdk.Params{
//		"fields": b24gosdk.Params{
//			"TITLE": "New deal",
//			"UF_CRM_ADDRESS": b24gosdk.Params{"ADDRESS_1": "…", "CITY": "…"},
//		},
//	}
//
// # It is an ALIAS, and that is the point
//
// Params is `= map[string]any`, not `map[string]any`. A defined type would be a
// different type: a function taking Params would reject a map[string]any the
// caller already had, every existing call site would need a conversion, and the
// two spellings could not be mixed inside one nested literal. As an alias they
// are the same type, so this is purely a shorter name — nothing in the SDK
// requires it, and code that never mentions Params keeps working unchanged.
type Params = map[string]any
