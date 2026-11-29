package internalgrpc

import (
	"context"
	"net"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// loggingInterceptor пишет в лог запрос.
func loggingInterceptor(logg Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()

		resp, err := handler(ctx, req)

		client := "unknown"
		if p, ok := peer.FromContext(ctx); ok {
			if host, _, splitErr := net.SplitHostPort(p.Addr.String()); splitErr == nil {
				client = host
			}
		}

		logg.Info(
			"grpc request",
			"client", client,
			"method", info.FullMethod,
			"status", status.Code(err).String(),
			"duration", time.Since(start),
		)

		return resp, err
	}
}
