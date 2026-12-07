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

type operatorKey struct{}

// AsOperator returns ctx marked as the operator's own request (one carrying
// the admin token): no per-visitor limit counts it. The daily AI cap still
// holds.
func AsOperator(ctx context.Context) context.Context {
	return context.WithValue(ctx, operatorKey{}, true)
}

// Operator reports whether ctx is the operator's own request.
func Operator(ctx context.Context) bool {
	v, _ := ctx.Value(operatorKey{}).(bool)
	return v
}
