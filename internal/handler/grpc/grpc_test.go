package grpc

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	storageerrors "github.com/webitel/logger/internal/storage/errors"
)

func TestUnaryInterceptorMapsBadRequest(t *testing.T) {
	_, err := unaryInterceptor(t.Context(), nil, nil, func(context.Context, any) (any, error) {
		return nil, storageerrors.NewDBBadRequestError("app.search.sort.invalid", "unknown")
	})

	st, ok := status.FromError(err)
	if !ok || st.Code() != codes.InvalidArgument {
		t.Fatalf("error = %v; want code %s", err, codes.InvalidArgument)
	}

	for _, want := range []string{`"id":"app.search.sort.invalid"`, `"code":400`} {
		if !strings.Contains(st.Message(), want) {
			t.Errorf("message = %q; want %q in it", st.Message(), want)
		}
	}
}
