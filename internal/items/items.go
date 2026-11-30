// Package items lists what a credential store holds, as names, and saves a
// new credential into a store, for the configuration app. It uses the user's
// own store access, creates no lease, and never puts a value in a listing.
// The daemon does not link it.
package items

// A Failure is fixed text that the app can show. It never holds a value or
// a store's own message.
type Failure string

func (f Failure) Error() string { return string(f) }
