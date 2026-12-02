package moduleapi

import "context"

type callerKey struct{}

// Caller is the client name and the id of the key it used.
type Caller struct {
	Client string
	KeyID  string
}

func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

func CallerFrom(ctx context.Context) Caller {
	c, _ := ctx.Value(callerKey{}).(Caller)
	return c
}
