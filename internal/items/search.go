package items

import "strings"

// A Named entry of a listing: a 1Password vault or item, or a Keeper record.
type Named interface{ Name() string }

// Search narrows a listing that the app holds in memory to the entries whose
// name contains query, ignoring case. It sends no request to the store: the
// stores list without a name filter, so a store-side search would read the
// whole level anyway.
func Search[T Named](listing []T, query string) []T {
	query = strings.ToLower(query)
	out := make([]T, 0, len(listing))
	for _, entry := range listing {
		if strings.Contains(strings.ToLower(entry.Name()), query) {
			out = append(out, entry)
		}
	}
	return out
}
