package grpcmiddleware

import (
	"context"
	"time"

	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Logging(log *logrus.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)

		st, ok := status.FromError(err)
		if !ok {
			st = status.FromContextError(err)
		}
		code := st.Code()

		entry := log.WithFields(logrus.Fields{
			"method":      info.FullMethod,
			"code":        code.String(),
			"duration_ms": time.Since(start).Milliseconds(),
		})

		// Log the result, not the request, response, or raw error text.
		switch code {
		case codes.OK, codes.Canceled, codes.InvalidArgument, codes.NotFound, codes.AlreadyExists,
			codes.PermissionDenied, codes.Unauthenticated, codes.FailedPrecondition, codes.OutOfRange:
			entry.Info("gRPC request completed")
		case codes.DeadlineExceeded, codes.Unavailable, codes.Aborted, codes.ResourceExhausted:
			entry.Warn("gRPC request failed")
		default:
			entry.Error("gRPC request failed")
		}
		return resp, err
	}
}
