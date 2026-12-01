package requestlog

import (
	"context"
	"crypto/rand"
	"fmt"
	"regexp"
)

type contextKey struct{}

var validID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func WithID(ctx context.Context, values []string) context.Context {
	var id string
	if len(values) == 1 && validID.MatchString(values[0]) {
		id = values[0]
	} else {
		var b [16]byte
		rand.Read(b[:])
		b[6] = (b[6] & 0x0f) | 0x40
		b[8] = (b[8] & 0x3f) | 0x80
		id = fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
	}
	return context.WithValue(ctx, contextKey{}, id)
}
func ID(ctx context.Context) string {
	id, _ := ctx.Value(contextKey{}).(string)
	return id
}
