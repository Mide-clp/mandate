// Package visitor carries who is asking, as the visitor limits key them
// (a keyed hash of the address and, when signed in, the wallet), from the
// limits middleware to the code that starts work on a visitor's behalf.
package visitor

import "context"

type ctxKey struct{}

// With returns ctx carrying the visitor's limit subjects.
func With(ctx context.Context, subjects []string) context.Context {
	return context.WithValue(ctx, ctxKey{}, subjects)
}

// From is the visitor's limit subjects, nil when the request came from no
// visitor (a loop, a test, the worker).
func From(ctx context.Context) []string {
	s, _ := ctx.Value(ctxKey{}).([]string)
	return s
}
