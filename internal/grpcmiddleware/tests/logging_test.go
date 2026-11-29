package grpcmiddleware_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	userv1 "github.com/Damirka228/PerkBack/gen/go/user/v1"
	"github.com/Damirka228/PerkBack/internal/grpcmiddleware"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func TestLoggingRecordsStatusWithoutRequestOrErrorDetails(t *testing.T) {
	const method = userv1.UserService_GetProfile_FullMethodName
	for _, tt := range []struct {
		name  string
		err   error
		code  codes.Code
		level logrus.Level
	}{
		{"success", nil, codes.OK, logrus.InfoLevel},
		{"missing_profile", status.Error(codes.NotFound, "profile not found"), codes.NotFound, logrus.InfoLevel},
		{"validation_error", status.Error(codes.InvalidArgument, "invalid argument"), codes.InvalidArgument, logrus.InfoLevel},
		{"canceled", context.Canceled, codes.Canceled, logrus.InfoLevel},
		{"deadline", context.DeadlineExceeded, codes.DeadlineExceeded, logrus.WarnLevel},
		{"unavailable", status.Error(codes.Unavailable, "service unavailable"), codes.Unavailable, logrus.WarnLevel},
		{"internal", status.Error(codes.Internal, "internal details"), codes.Internal, logrus.ErrorLevel},
		{"unknown", errors.New("private database details"), codes.Unknown, logrus.ErrorLevel},
	} {
		t.Run(tt.name, func(t *testing.T) {
			log, hook := logtest.NewNullLogger()
			ctx := t.Context()
			req := &userv1.GetProfileRequest{UserId: "private-user-id"}
			want := &userv1.GetProfileResponse{UserId: req.UserId}
			got, err := grpcmiddleware.Logging(log)(ctx, req, &grpc.UnaryServerInfo{FullMethod: method},
				func(gotCtx context.Context, gotReq any) (any, error) {
					if gotCtx != ctx || gotReq != req {
						t.Error("handler did not receive original context and request")
					}
					return want, tt.err
				},
			)
			if got != want || err != tt.err {
				t.Fatalf("logging changed handler result: (%v, %v)", got, err)
			}

			entries := hook.AllEntries()
			if len(entries) != 1 {
				t.Fatalf("log entries = %d, want 1", len(entries))
			}
			entry := entries[0]
			if entry.Level != tt.level || entry.Data["method"] != method || entry.Data["code"] != tt.code.String() {
				t.Errorf("log entry = %+v, want level %s, method %s, code %s", entry, tt.level, method, tt.code)
			}
			if duration, ok := entry.Data["duration_ms"].(int64); !ok || duration < 0 || len(entry.Data) != 3 {
				t.Errorf("log fields = %+v, want only method, code and duration_ms", entry.Data)
			}
		})
	}
}

type profileHandler struct {
	userv1.UnimplementedUserServiceServer
}

func (profileHandler) GetProfile(_ context.Context, req *userv1.GetProfileRequest) (*userv1.GetProfileResponse, error) {
	if req.GetUserId() == "panic" {
		panic("test panic")
	}
	return &userv1.GetProfileResponse{UserId: req.GetUserId()}, nil
}

func TestUnaryServerOptionLogsRecoveredStatusAndServerContinues(t *testing.T) {
	log, hook := logtest.NewNullLogger()
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer(grpcmiddleware.UnaryServerOption(log))
	userv1.RegisterUserServiceServer(server, profileHandler{})
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		if err := <-done; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Errorf("serve test gRPC: %v", err)
		}
	})

	conn, err := grpc.NewClient(
		"passthrough:///test",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	client := userv1.NewUserServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err = client.GetProfile(ctx, &userv1.GetProfileRequest{UserId: "panic"})
	if status.Code(err) != codes.Internal || status.Convert(err).Message() != "internal server error" {
		t.Fatalf("panic RPC returned %v, want sanitized Internal", err)
	}
	got, err := client.GetProfile(ctx, &userv1.GetProfileRequest{UserId: "user-1"})
	if err != nil || got.GetUserId() != "user-1" {
		t.Fatalf("RPC after panic = (%v, %v), want successful profile", got, err)
	}

	entries := hook.AllEntries()
	if len(entries) != 3 {
		t.Fatalf("log entries = %d, want recovery, Internal and OK", len(entries))
	}
	if entries[0].Data["stack"] == nil || entries[1].Data["code"] != "Internal" || entries[2].Data["code"] != "OK" {
		t.Errorf("expected panic stack followed by Internal and OK: %+v", entries)
	}
}
