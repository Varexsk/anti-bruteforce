package internalgrpc

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/varexsk/anti-bruteforce/internal/server/grpc/pb"
	"github.com/varexsk/anti-bruteforce/internal/storage"
	"google.golang.org/grpc"
)

// Application — бизнес-логика.
type Application interface {
	Check(login, password, ip string) (bool, error)
	Reset(login, ip string) error
	AddToList(ctx context.Context, list storage.ListType, subnet string) error
	RemoveFromList(ctx context.Context, list storage.ListType, subnet string) error
}

type Logger interface {
	Info(msg string, args ...any)
	Error(msg string, args ...any)
}

var _ pb.AntiBruteforceServiceServer = (*Server)(nil)

type Server struct {
	pb.UnimplementedAntiBruteforceServiceServer

	app    Application
	logg   Logger
	addr   string
	server *grpc.Server
}

// New создаёт сервер и регистрирует в нём сервис.
func New(logg Logger, app Application, addr string) *Server {
	s := &Server{logg: logg, app: app, addr: addr}

	s.server = grpc.NewServer(
		grpc.ChainUnaryInterceptor(loggingInterceptor(logg)),
	)
	pb.RegisterAntiBruteforceServiceServer(s.server, s)
	return s
}

// Start слушает адрес и обслуживает запросы.
func (s *Server) Start(ctx context.Context) error {
	var lc net.ListenConfig
	lis, err := lc.Listen(ctx, "tcp", s.addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	s.logg.Info("starting grpc server", "addr", s.addr)
	if err := s.server.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

// Stop дожидается завершения текущих запросов.
func (s *Server) Stop(ctx context.Context) {
	s.logg.Info("stopping grpc server")

	done := make(chan struct{})
	go func() {
		s.server.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		s.logg.Error("graceful stop timed out, forcing stop")
		s.server.Stop()
	}
}

func (s *Server) Check(_ context.Context, req *pb.CheckRequest) (*pb.CheckResponse, error) {
	ok, err := s.app.Check(req.GetLogin(), req.GetPassword(), req.GetIp())
	if err != nil {
		return nil, s.toStatus(err)
	}
	return &pb.CheckResponse{Ok: ok}, nil
}

func (s *Server) Reset(_ context.Context, req *pb.ResetRequest) (*pb.ResetResponse, error) {
	if err := s.app.Reset(req.GetLogin(), req.GetIp()); err != nil {
		return nil, s.toStatus(err)
	}
	return &pb.ResetResponse{}, nil
}

func (s *Server) AddToBlacklist(
	ctx context.Context, req *pb.AddToBlacklistRequest,
) (*pb.AddToBlacklistResponse, error) {
	if err := s.addTo(ctx, storage.Black, req.GetSubnet()); err != nil {
		return nil, err
	}
	return &pb.AddToBlacklistResponse{}, nil
}

func (s *Server) RemoveFromBlacklist(
	ctx context.Context, req *pb.RemoveFromBlacklistRequest,
) (*pb.RemoveFromBlacklistResponse, error) {
	if err := s.removeFrom(ctx, storage.Black, req.GetSubnet()); err != nil {
		return nil, err
	}
	return &pb.RemoveFromBlacklistResponse{}, nil
}

func (s *Server) AddToWhitelist(
	ctx context.Context, req *pb.AddToWhitelistRequest,
) (*pb.AddToWhitelistResponse, error) {
	if err := s.addTo(ctx, storage.White, req.GetSubnet()); err != nil {
		return nil, err
	}
	return &pb.AddToWhitelistResponse{}, nil
}

func (s *Server) RemoveFromWhitelist(
	ctx context.Context, req *pb.RemoveFromWhitelistRequest,
) (*pb.RemoveFromWhitelistResponse, error) {
	if err := s.removeFrom(ctx, storage.White, req.GetSubnet()); err != nil {
		return nil, err
	}
	return &pb.RemoveFromWhitelistResponse{}, nil
}

func (s *Server) addTo(ctx context.Context, list storage.ListType, subnet string) error {
	if err := s.app.AddToList(ctx, list, subnet); err != nil {
		return s.toStatus(err)
	}
	return nil
}

func (s *Server) removeFrom(ctx context.Context, list storage.ListType, subnet string) error {
	if err := s.app.RemoveFromList(ctx, list, subnet); err != nil {
		return s.toStatus(err)
	}
	return nil
}
