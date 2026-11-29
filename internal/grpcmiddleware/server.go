package grpcmiddleware

import (
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
)

// UnaryServerOption logs the final status, including Internal returned by Recovery.
func UnaryServerOption(log *logrus.Logger) grpc.ServerOption {
	return grpc.ChainUnaryInterceptor(Logging(log), Recovery(log))
}
