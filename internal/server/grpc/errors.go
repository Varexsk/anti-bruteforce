package internalgrpc

import (
	"errors"

	"github.com/varexsk/anti-bruteforce/internal/app"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// toStatus переводит ошибку app в gRPC-статус.
func (s *Server) toStatus(err error) error {
	switch {
	case errors.Is(err, app.ErrInvalidRequest):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, app.ErrAlreadyExists):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, app.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	default:
		s.logg.Error("internal error", "error", err)
		return status.Error(codes.Internal, "internal error")
	}
}
