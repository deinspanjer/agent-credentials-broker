package items

import (
	"context"
	"slices"
	"testing"
)

func TestSearchFiltersTheListingInMemory(t *testing.T) {
	requests := 0
	k := &Keeper{run: func(context.Context, []byte, []byte) ([]byte, error) {
		requests++
		return []byte(`{"status": "ok", "records": [
			{"uid": "RVhBTVBMRS1SRUNPUkQtMQ", "title": "EXAMPLE-RECORD", "type": "login"},
			{"uid": "T1RIRVItUkVDT1JELVVJRA", "title": "OTHER-RECORD", "type": "login"}]}`), nil
	}}
	records, err := k.Records(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string][]string{
		"EXAMPLE": {"EXAMPLE-RECORD"}, "example-r": {"EXAMPLE-RECORD"}, "-record": {"EXAMPLE-RECORD", "OTHER-RECORD"},
		"": {"EXAMPLE-RECORD", "OTHER-RECORD"}, "MISSING": {},
	} {
		var got []string
		for _, r := range Search(records, query) {
			got = append(got, r.Title)
		}
		if !slices.Equal(got, want) && !(len(got) == 0 && len(want) == 0) {
			t.Fatalf("search %q: %v", query, got)
		}
	}
	if requests != 1 {
		t.Fatalf("searches sent %d requests to Keeper", requests-1)
	}

	s := exampleStore()
	items, _ := NewOnePassword(s, true).Items(t.Context(), "examplevaultid000000000000")
	calls := len(s.calls)
	if got := Search(items, "item"); len(got) != 1 || got[0].Title != "EXAMPLE-ITEM" || len(s.calls) != calls {
		t.Fatal("a 1Password search did not narrow in memory")
	}
}
