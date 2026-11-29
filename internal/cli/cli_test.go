package cli

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/varexsk/anti-bruteforce/internal/server/grpc/pb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const (
	subnet   = "192.1.1.0/25"
	login    = "user"
	clientIP = "10.0.0.1"

	flagLogin = "-login"
)

type fakeClient struct {
	ok     bool
	err    error
	method string
	req    proto.Message
}

func (c *fakeClient) record(method string, req proto.Message) error {
	c.method, c.req = method, req
	return c.err
}

func (c *fakeClient) Check(_ context.Context, in *pb.CheckRequest, _ ...grpc.CallOption) (*pb.CheckResponse, error) {
	if err := c.record("Check", in); err != nil {
		return nil, err
	}
	return &pb.CheckResponse{Ok: c.ok}, nil
}

func (c *fakeClient) Reset(_ context.Context, in *pb.ResetRequest, _ ...grpc.CallOption) (*pb.ResetResponse, error) {
	return &pb.ResetResponse{}, c.record("Reset", in)
}

func (c *fakeClient) AddToBlacklist(
	_ context.Context, in *pb.AddToBlacklistRequest, _ ...grpc.CallOption,
) (*pb.AddToBlacklistResponse, error) {
	return &pb.AddToBlacklistResponse{}, c.record("AddToBlacklist", in)
}

func (c *fakeClient) RemoveFromBlacklist(
	_ context.Context, in *pb.RemoveFromBlacklistRequest, _ ...grpc.CallOption,
) (*pb.RemoveFromBlacklistResponse, error) {
	return &pb.RemoveFromBlacklistResponse{}, c.record("RemoveFromBlacklist", in)
}

func (c *fakeClient) AddToWhitelist(
	_ context.Context, in *pb.AddToWhitelistRequest, _ ...grpc.CallOption,
) (*pb.AddToWhitelistResponse, error) {
	return &pb.AddToWhitelistResponse{}, c.record("AddToWhitelist", in)
}

func (c *fakeClient) RemoveFromWhitelist(
	_ context.Context, in *pb.RemoveFromWhitelistRequest, _ ...grpc.CallOption,
) (*pb.RemoveFromWhitelistResponse, error) {
	return &pb.RemoveFromWhitelistResponse{}, c.record("RemoveFromWhitelist", in)
}

func run(t *testing.T, c *fakeClient, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := Run(context.Background(), c, args, &out)
	return out.String(), err
}

func TestListCommands(t *testing.T) {
	tests := []struct {
		args       []string
		wantMethod string
		wantReq    proto.Message
		wantOut    string
	}{
		{
			args:       []string{listBlack, actionAdd, subnet},
			wantMethod: "AddToBlacklist",
			wantReq:    &pb.AddToBlacklistRequest{Subnet: subnet},
			wantOut:    subnet + " added to blacklist\n",
		},
		{
			args:       []string{listBlack, actionRemove, subnet},
			wantMethod: "RemoveFromBlacklist",
			wantReq:    &pb.RemoveFromBlacklistRequest{Subnet: subnet},
			wantOut:    subnet + " removed from blacklist\n",
		},
		{
			args:       []string{listWhite, actionAdd, subnet},
			wantMethod: "AddToWhitelist",
			wantReq:    &pb.AddToWhitelistRequest{Subnet: subnet},
			wantOut:    subnet + " added to whitelist\n",
		},
		{
			args:       []string{listWhite, actionRemove, subnet},
			wantMethod: "RemoveFromWhitelist",
			wantReq:    &pb.RemoveFromWhitelistRequest{Subnet: subnet},
			wantOut:    subnet + " removed from whitelist\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.wantMethod, func(t *testing.T) {
			c := &fakeClient{}

			out, err := run(t, c, tt.args...)
			require.NoError(t, err)
			require.Equal(t, tt.wantOut, out)
			require.Equal(t, tt.wantMethod, c.method)
			require.True(t, proto.Equal(tt.wantReq, c.req), "got request %v", c.req)
		})
	}
}

func TestReset(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantReq *pb.ResetRequest
	}{
		{name: "login only", args: []string{flagLogin, login}, wantReq: &pb.ResetRequest{Login: login}},
		{name: "ip only", args: []string{"-ip", clientIP}, wantReq: &pb.ResetRequest{Ip: clientIP}},
		{
			name:    "both",
			args:    []string{flagLogin, login, "-ip", clientIP},
			wantReq: &pb.ResetRequest{Login: login, Ip: clientIP},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &fakeClient{}

			out, err := run(t, c, append([]string{cmdReset}, tt.args...)...)
			require.NoError(t, err)
			require.Contains(t, out, "buckets reset")
			require.Equal(t, "Reset", c.method)
			require.True(t, proto.Equal(tt.wantReq, c.req), "got request %v", c.req)
		})
	}
}

func TestCheck(t *testing.T) {
	for _, tt := range []struct {
		ok      bool
		wantOut string
	}{
		{ok: true, wantOut: "allowed\n"},
		{ok: false, wantOut: "denied\n"},
	} {
		t.Run(tt.wantOut, func(t *testing.T) {
			c := &fakeClient{ok: tt.ok}

			out, err := run(t, c, "check", flagLogin, login, "-password", "secret", "-ip", clientIP)
			require.NoError(t, err)
			require.Equal(t, tt.wantOut, out)
			require.True(t, proto.Equal(&pb.CheckRequest{Login: login, Password: "secret", Ip: clientIP}, c.req))
		})
	}
}

func TestHelp(t *testing.T) {
	out, err := run(t, &fakeClient{}, "help")
	require.NoError(t, err)
	require.Equal(t, Usage, out)
}

func TestUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "no command", args: nil},
		{name: "unknown command", args: []string{"greylist"}},
		{name: "list without args", args: []string{listBlack}},
		{name: "list without subnet", args: []string{listBlack, actionAdd}},
		{name: "list with extra args", args: []string{listBlack, actionAdd, subnet, "extra"}},
		{name: "unknown list action", args: []string{listWhite, "drop", subnet}},
		{name: "reset without args", args: []string{cmdReset}},
		{name: "reset unknown flag", args: []string{cmdReset, "-password", "x"}},
		{name: "reset positional arg", args: []string{cmdReset, flagLogin, login, "extra"}},
		{name: "check unknown flag", args: []string{"check", "-user", login}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &fakeClient{}

			_, err := run(t, c, tt.args...)
			require.ErrorIs(t, err, ErrUsage)
			require.Empty(t, c.method, "usage error must not call the service")
		})
	}
}

func TestServiceErrorIsReadable(t *testing.T) {
	c := &fakeClient{err: status.Error(codes.NotFound, "subnet not found: 192.1.1.0/25 in blacklist list")}

	out, err := run(t, c, listBlack, actionRemove, subnet)
	require.Empty(t, out)
	require.EqualError(t, err, "NotFound: subnet not found: 192.1.1.0/25 in blacklist list")
	require.NotErrorIs(t, err, ErrUsage, "service error is not a usage error")
}
