package b24gosdk

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// The batch a real integration writes: create n things, get n ids.
//
// The order is the SUBMISSION order, which is the only order that lets a caller
// line the ids up with whatever it built the batch from. The command ids here
// sort the other way round on purpose — a slice built by ranging the result maps
// would come back reversed and nobody would notice, because both orders look
// like a list of plausible identifiers.
func TestBatchIDsComeBackInSubmissionOrder(t *testing.T) {
	srv := batchServer(t, `{"result":{
		"result":{"z":101,"m":102,"a":103},
		"result_error":[],"result_total":[],"result_next":[]
	}}`, nil)
	defer srv.Close()

	b := NewBatch()
	for _, id := range []CmdID{"z", "m", "a"} {
		if err := b.AddAs(id, "crm.deal.add", map[string]any{"fields": map[string]any{"TITLE": "d"}}); err != nil {
			t.Fatal(err)
		}
	}

	res, err := NewClient(srv.URL).Core().CallBatch(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := res.IDs()
	if err != nil {
		t.Fatalf("IDs: %v", err)
	}
	want := []ID{101, 102, 103}
	if len(ids) != len(want) {
		t.Fatalf("IDs = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("IDs = %v, want %v: the ids are not in submission order", ids, want)
		}
	}
}

// A command that failed leaves a ZERO in its own position, and does not shorten
// the slice.
//
// This is the whole reason IDs returns a fixed-length slice. A caller lines the
// result up with the list it built the batch from — ids[i] belongs to items[i] —
// and dropping the gaps would slide every id after the first failure onto the
// wrong entity. That is not an error anywhere: the ids are all real, they are
// just attached to the wrong things, and the next update writes to whichever
// entity it lands on.
func TestBatchIDsKeepAFailedCommandsPosition(t *testing.T) {
	srv := batchServer(t, `{"result":{
		"result":{"a":11,"c":13},
		"result_error":{"b":{"error":"ERROR_CORE","error_description":"field is invalid"}},
		"result_total":[],"result_next":[]
	}}`, nil)
	defer srv.Close()

	b := NewBatch()
	for _, id := range []CmdID{"a", "b", "c"} {
		if err := b.AddAs(id, "crm.deal.add", nil); err != nil {
			t.Fatal(err)
		}
	}

	res, _ := NewClient(srv.URL).Core().CallBatch(context.Background(), b)
	ids, err := res.IDs()
	if err == nil {
		t.Fatal("a failed command must be reported, not silently zeroed")
	}
	if len(ids) != 3 {
		t.Fatalf("IDs = %v, want three entries, one per command", ids)
	}
	if ids[0] != 11 {
		t.Errorf("ids[0] = %d, want 11", ids[0])
	}
	if !ids[1].IsZero() {
		t.Errorf("ids[1] = %d, want the zero of the failed command", ids[1])
	}
	if ids[2] != 13 {
		t.Errorf("ids[2] = %d, want 13: the third id slid into the gap", ids[2])
	}
	// The error carries the portal's own failure, so a caller can branch on the
	// code rather than on the text.
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "ERROR_CORE" {
		t.Errorf("err = %v, want it to wrap the *APIError", err)
	}
	if !strings.Contains(err.Error(), `"b"`) {
		t.Errorf("err = %v, want it to name the command that has no id", err)
	}
}

// Identifiers arrive as a number in some families and a quoted number in others,
// and a batch can hold both. IDs must not care.
func TestBatchIDsAcceptBothWireSpellings(t *testing.T) {
	srv := batchServer(t, `{"result":{
		"result":{"num":6687,"str":"3711"},
		"result_error":[],"result_total":[],"result_next":[]
	}}`, nil)
	defer srv.Close()

	b := NewBatch()
	_ = b.AddAs("num", "disk.folder.addsubfolder", nil)
	_ = b.AddAs("str", "tasks.task.add", nil)

	res, err := NewClient(srv.URL).Core().CallBatch(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := res.IDs()
	if err != nil {
		t.Fatalf("IDs: %v", err)
	}
	if ids[0] != 6687 || ids[1] != 3711 {
		t.Errorf("IDs = %v, want [6687 3711]", ids)
	}
}

// A result that is not an identifier is a gap with an explanation, not a
// plausible 0.
//
// crm.deal.update answers true and crm.item.add wraps its id in {"item":{…}}.
// Decoding either into 0 would hand back a slice that looks entirely normal, and
// a caller that then deletes by those ids deletes nothing — or, worse, deletes
// whatever entity 0 resolves to on some other method.
func TestBatchIDsRefuseAResultThatIsNotAnIdentifier(t *testing.T) {
	srv := batchServer(t, `{"result":{
		"result":{"add":42,"upd":true,"item":{"item":{"id":7}}},
		"result_error":[],"result_total":[],"result_next":[]
	}}`, nil)
	defer srv.Close()

	b := NewBatch()
	_ = b.AddAs("add", "crm.deal.add", nil)
	_ = b.AddAs("upd", "crm.deal.update", nil)
	_ = b.AddAs("item", "crm.item.add", nil)

	res, err := NewClient(srv.URL).Core().CallBatch(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := res.IDs()
	if err == nil {
		t.Fatal("true and a wrapped object are not identifiers; IDs reported no error")
	}
	if ids[0] != 42 {
		t.Errorf("ids[0] = %d, want 42: the command that DID answer an id was lost", ids[0])
	}
	if !ids[1].IsZero() || !ids[2].IsZero() {
		t.Errorf("IDs = %v, want zeros where there is no identifier", ids)
	}
	for _, want := range []string{"upd", "item", "crm.deal.update", "crm.item.add"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want it to name %q", err, want)
		}
	}
}

// A command that succeeded and answered null is still a command with no id.
//
// b24.ID decodes null and "" to zero on purpose: an unset identifier is a normal
// Bitrix24 answer for a FIELD. As a whole result it is not — nothing was
// identified — and a zero that slipped through here would be the one gap in the
// slice with no error beside it, which is precisely the gap a caller would then
// pass to delete.
func TestBatchIDsRefuseAnEmptyIdentifier(t *testing.T) {
	srv := batchServer(t, `{"result":{
		"result":{"a":5,"null":null,"empty":""},
		"result_error":[],"result_total":[],"result_next":[]
	}}`, nil)
	defer srv.Close()

	b := NewBatch()
	for _, id := range []CmdID{"a", "null", "empty"} {
		_ = b.AddAs(id, "some.add", nil)
	}

	res, err := NewClient(srv.URL).Core().CallBatch(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := res.IDs()
	if err == nil {
		t.Fatal("null and \"\" produced ids with no error")
	}
	if ids[0] != 5 || !ids[1].IsZero() || !ids[2].IsZero() {
		t.Errorf("IDs = %v, want [5 0 0]", ids)
	}
	for _, want := range []string{"null", "empty"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want it to name %q", err, want)
		}
	}
}

// A command Halt skipped never produced anything, and says so. It is a different
// thing from a command that ran and failed, and the error keeps them apart.
func TestBatchIDsReportACommandThatNeverRan(t *testing.T) {
	srv := batchServer(t, `{"result":{
		"result":{"a":1},
		"result_error":{"b":{"error":"BOOM"}},
		"result_total":[],"result_next":[]
	}}`, nil)
	defer srv.Close()

	b := NewBatch()
	b.Halt = true
	_ = b.AddAs("a", "crm.deal.add", nil)
	_ = b.AddAs("b", "crm.deal.add", nil)
	_ = b.AddAs("c", "crm.deal.add", nil)

	res, _ := NewClient(srv.URL).Core().CallBatch(context.Background(), b)
	ids, err := res.IDs()
	if err == nil {
		t.Fatal("IDs reported no error for a halted batch")
	}
	if len(ids) != 3 || ids[0] != 1 || !ids[1].IsZero() || !ids[2].IsZero() {
		t.Errorf("IDs = %v, want [1 0 0]", ids)
	}
	if !strings.Contains(err.Error(), "did not run") {
		t.Errorf("err = %v, want it to say c never ran", err)
	}
}

// Methods are safe on a nil receiver everywhere else in this SDK, and a nil
// *BatchResult is exactly what a caller holds after a transport failure.
func TestBatchIDsOnNilResult(t *testing.T) {
	var res *BatchResult
	ids, err := res.IDs()
	if err == nil {
		t.Error("IDs on a nil result returned no error")
	}
	if ids != nil {
		t.Errorf("IDs = %v, want nil", ids)
	}
}
