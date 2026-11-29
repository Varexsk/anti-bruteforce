package internalgrpc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/varexsk/anti-bruteforce/internal/app"
	"github.com/varexsk/anti-bruteforce/internal/server/grpc/pb"
	"github.com/varexsk/anti-bruteforce/internal/storage"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

var _ Application = (*app.App)(nil)

const (
	login    = "user"
	password = "secret"
	clientIP = "10.0.0.1"
	subnet   = "192.1.1.0/25"

	opAdd    = "add"
	opRemove = "remove"
)

type listCall struct {
	op     string // opAdd | opRemove
	list   storage.ListType
	subnet string
}

type fakeApp struct {
	mu        sync.Mutex
	ok        bool
	err       error
	check     []string
	reset     []string
	listCalls []listCall

	entered chan struct{}
	release chan struct{}
}

func (f *fakeApp) Check(login, password, ip string) (bool, error) {
	if f.entered != nil {
		f.entered <- struct{}{}
		<-f.release
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check = []string{login, password, ip}
	return f.ok, f.err
}

func (f *fakeApp) Reset(login, ip string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reset = []string{login, ip}
	return f.err
}

func (f *fakeApp) AddToList(_ context.Context, list storage.ListType, subnet string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls = append(f.listCalls, listCall{opAdd, list, subnet})
	return f.err
}

func (f *fakeApp) RemoveFromList(_ context.Context, list storage.ListType, subnet string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls = append(f.listCalls, listCall{opRemove, list, subnet})
	return f.err
}

type fakeLogger struct {
	mu   sync.Mutex
	msgs []string
}

func (l *fakeLogger) Info(msg string, args ...any)  { l.add(msg, args) }
func (l *fakeLogger) Error(msg string, args ...any) { l.add(msg, args) }

func (l *fakeLogger) add(msg string, args []any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.msgs = append(l.msgs, fmt.Sprint(append([]any{msg}, args...)...))
}

func (l *fakeLogger) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.msgs...)
}

func newTestClient(t *testing.T, a Application, logg Logger) (pb.AntiBruteforceServiceClient, *Server) {
	t.Helper()

	lis := bufconn.Listen(1024 * 1024)
	s := New(logg, a, "")
	go func() { _ = s.server.Serve(lis) }()
	t.Cleanup(s.server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	return pb.NewAntiBruteforceServiceClient(conn), s
}

func TestCheck(t *testing.T) {
	for _, ok := range []bool{true, false} {
		t.Run(fmt.Sprintf("ok=%v", ok), func(t *testing.T) {
			a := &fakeApp{ok: ok}
			client, _ := newTestClient(t, a, &fakeLogger{})

			resp, err := client.Check(context.Background(),
				&pb.CheckRequest{Login: login, Password: password, Ip: clientIP})
			require.NoError(t, err)
			require.Equal(t, ok, resp.GetOk())
			require.Equal(t, []string{login, password, clientIP}, a.check)
		})
	}
}

func TestReset(t *testing.T) {
	a := &fakeApp{}
	client, _ := newTestClient(t, a, &fakeLogger{})

	_, err := client.Reset(context.Background(), &pb.ResetRequest{Login: login, Ip: clientIP})
	require.NoError(t, err)
	require.Equal(t, []string{login, clientIP}, a.reset)
}

func TestListMethods(t *testing.T) {
	tests := []struct {
		name string
		call func(c pb.AntiBruteforceServiceClient) error
		want listCall
	}{
		{
			name: "AddToBlacklist",
			call: func(c pb.AntiBruteforceServiceClient) error {
				_, err := c.AddToBlacklist(context.Background(), &pb.AddToBlacklistRequest{Subnet: subnet})
				return err
			},
			want: listCall{opAdd, storage.Black, subnet},
		},
		{
			name: "RemoveFromBlacklist",
			call: func(c pb.AntiBruteforceServiceClient) error {
				_, err := c.RemoveFromBlacklist(context.Background(), &pb.RemoveFromBlacklistRequest{Subnet: subnet})
				return err
			},
			want: listCall{opRemove, storage.Black, subnet},
		},
		{
			name: "AddToWhitelist",
			call: func(c pb.AntiBruteforceServiceClient) error {
				_, err := c.AddToWhitelist(context.Background(), &pb.AddToWhitelistRequest{Subnet: subnet})
				return err
			},
			want: listCall{opAdd, storage.White, subnet},
		},
		{
			name: "RemoveFromWhitelist",
			call: func(c pb.AntiBruteforceServiceClient) error {
				_, err := c.RemoveFromWhitelist(context.Background(), &pb.RemoveFromWhitelistRequest{Subnet: subnet})
				return err
			},
			want: listCall{opRemove, storage.White, subnet},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Run("ok", func(t *testing.T) {
				a := &fakeApp{}
				client, _ := newTestClient(t, a, &fakeLogger{})

				require.NoError(t, tt.call(client))
				require.Equal(t, []listCall{tt.want}, a.listCalls)
			})

			t.Run("error is mapped", func(t *testing.T) {
				a := &fakeApp{err: app.ErrNotFound}
				client, _ := newTestClient(t, a, &fakeLogger{})

				require.Equal(t, codes.NotFound, status.Code(tt.call(client)))
			})
		})
	}
}

func TestErrorMapping(t *testing.T) {
	errDB := errors.New("dial tcp 10.0.0.5:5432: connection refused")

	tests := []struct {
		name     string
		err      error
		wantCode codes.Code
		wantMsg  string
	}{
		{
			name:     "invalid request",
			err:      fmt.Errorf("%w: invalid ip %q", app.ErrInvalidRequest, "abc"),
			wantCode: codes.InvalidArgument,
			wantMsg:  `invalid request: invalid ip "abc"`,
		},
		{name: "already exists", err: app.ErrAlreadyExists, wantCode: codes.AlreadyExists, wantMsg: "subnet already exists"},
		{name: "not found", err: app.ErrNotFound, wantCode: codes.NotFound, wantMsg: "subnet not found"},
		{name: "internal error is hidden", err: errDB, wantCode: codes.Internal, wantMsg: "internal error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logg := &fakeLogger{}
			client, _ := newTestClient(t, &fakeApp{err: tt.err}, logg)

			_, err := client.Check(context.Background(),
				&pb.CheckRequest{Login: login, Password: password, Ip: clientIP})

			st := status.Convert(err)
			require.Equal(t, tt.wantCode, st.Code())
			require.Equal(t, tt.wantMsg, st.Message())
		})
	}

	t.Run("internal error details go to log", func(t *testing.T) {
		logg := &fakeLogger{}
		client, _ := newTestClient(t, &fakeApp{err: errDB}, logg)

		_, err := client.Check(context.Background(), &pb.CheckRequest{Login: login, Password: password, Ip: clientIP})
		require.Error(t, err)

		require.Eventually(t, func() bool {
			for _, m := range logg.all() {
				if m == fmt.Sprint("internal error", "error", errDB) {
					return true
				}
			}
			return false
		}, time.Second, 10*time.Millisecond)
	})
}

func TestInterceptorLogsRequestWithoutPassword(t *testing.T) {
	logg := &fakeLogger{}
	client, _ := newTestClient(t, &fakeApp{ok: true}, logg)

	_, err := client.Check(context.Background(), &pb.CheckRequest{Login: login, Password: password, Ip: clientIP})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		for _, m := range logg.all() {
			if containsAll(m, "grpc request", pb.AntiBruteforceService_Check_FullMethodName, "OK") {
				return true
			}
		}
		return false
	}, time.Second, 10*time.Millisecond)

	for _, m := range logg.all() {
		require.NotContains(t, m, password, "password must never be logged")
	}
}

func TestStartStop(t *testing.T) {
	s := New(&fakeLogger{}, &fakeApp{}, "127.0.0.1:0")

	errCh := make(chan error, 1)
	go func() { errCh <- s.Start(context.Background()) }()

	s.Stop(context.Background())

	select {
	case err := <-errCh:
		require.NoError(t, err, "Start must return nil after Stop")
	case <-time.After(5 * time.Second):
		t.Fatal("Start did not return after Stop")
	}
}

func TestStartInvalidAddr(t *testing.T) {
	s := New(&fakeLogger{}, &fakeApp{}, "not-an-address")

	require.Error(t, s.Start(context.Background()))
}

func TestStopForcesAfterTimeout(t *testing.T) {
	a := &fakeApp{entered: make(chan struct{}), release: make(chan struct{})}
	logg := &fakeLogger{}
	client, s := newTestClient(t, a, logg)

	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(a.release) }) }
	t.Cleanup(release)

	callErr := make(chan error, 1)
	go func() {
		_, err := client.Check(context.Background(), &pb.CheckRequest{Login: login, Password: password, Ip: clientIP})
		callErr <- err
	}()
	<-a.entered

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	stopped := make(chan struct{})
	go func() {
		s.Stop(ctx)
		close(stopped)
	}()

	select {
	case err := <-callErr:
		require.Error(t, err, "in-flight request must be aborted by forced stop")
	case <-time.After(5 * time.Second):
		t.Fatal("client was not disconnected by forced stop")
	}

	release()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop did not return")
	}

	require.Contains(t, logg.all(), "graceful stop timed out, forcing stop")
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}
