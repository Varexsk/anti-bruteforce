//go:build integration

package integration

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/varexsk/anti-bruteforce/internal/server/grpc/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func check(t *testing.T, login, password, ip string) bool {
	t.Helper()
	resp, err := client.Check(context.Background(), &pb.CheckRequest{Login: login, Password: password, Ip: ip})
	require.NoError(t, err)
	return resp.GetOk()
}

func requireCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	require.Equal(t, want, status.Code(err), "error: %v", err)
}

func addToBlacklist(t *testing.T, subnet string) {
	t.Helper()
	_, err := client.AddToBlacklist(context.Background(), &pb.AddToBlacklistRequest{Subnet: subnet})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = client.RemoveFromBlacklist(context.Background(), &pb.RemoveFromBlacklistRequest{Subnet: subnet})
	})
}

func addToWhitelist(t *testing.T, subnet string) {
	t.Helper()
	_, err := client.AddToWhitelist(context.Background(), &pb.AddToWhitelistRequest{Subnet: subnet})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = client.RemoveFromWhitelist(context.Background(), &pb.RemoveFromWhitelistRequest{Subnet: subnet})
	})
}

func TestLoginLimit(t *testing.T) {
	for i := range loginLimit {
		require.True(t, check(t, "login-limit", fmt.Sprintf("p%d", i), fmt.Sprintf("10.1.0.%d", i+1)))
	}
	require.False(t, check(t, "login-limit", "p-last", "10.1.0.100"))
}

func TestPasswordLimit(t *testing.T) {
	for i := range passwordLimit {
		require.True(t, check(t, fmt.Sprintf("pw-user%d", i), "same-password", fmt.Sprintf("10.2.0.%d", i+1)))
	}
	require.False(t, check(t, "pw-user-last", "same-password", "10.2.0.100"))
}

func TestIPLimit(t *testing.T) {
	for i := range ipLimit {
		require.True(t, check(t, fmt.Sprintf("ip-user%d", i), fmt.Sprintf("ip-p%d", i), "10.3.0.1"))
	}
	require.False(t, check(t, "ip-user-last", "ip-p-last", "10.3.0.1"))
}

func TestLimitRestoresOverTime(t *testing.T) {
	for i := range loginLimit {
		require.True(t, check(t, "restore", fmt.Sprintf("p%d", i), fmt.Sprintf("10.4.0.%d", i+1)))
	}
	require.False(t, check(t, "restore", "p-x", "10.4.0.50"))

	time.Sleep(interval/loginLimit + 200*time.Millisecond)

	require.True(t, check(t, "restore", "p-y", "10.4.0.51"))
	require.False(t, check(t, "restore", "p-z", "10.4.0.52"))
}

func TestDeniedAttemptDoesNotSpendOtherLimits(t *testing.T) {
	for i := range loginLimit {
		require.True(t, check(t, "spend-a", fmt.Sprintf("p%d", i), "10.5.0.1"))
	}
	for i := range 5 {
		require.False(t, check(t, "spend-a", fmt.Sprintf("x%d", i), "10.5.0.1"))
	}

	for i := range ipLimit - loginLimit {
		require.True(t, check(t, fmt.Sprintf("spend-b%d", i), fmt.Sprintf("y%d", i), "10.5.0.1"))
	}
	require.False(t, check(t, "spend-c", "z", "10.5.0.1"))
}

func TestCheckInvalidRequest(t *testing.T) {
	ctx := context.Background()

	_, err := client.Check(ctx, &pb.CheckRequest{Login: "u", Password: "p", Ip: "not-an-ip"})
	requireCode(t, err, codes.InvalidArgument)

	_, err = client.Check(ctx, &pb.CheckRequest{Login: "", Password: "p", Ip: "10.6.0.1"})
	requireCode(t, err, codes.InvalidArgument)
}

func TestResetLogin(t *testing.T) {
	for i := range loginLimit {
		require.True(t, check(t, "reset-login", fmt.Sprintf("p%d", i), fmt.Sprintf("10.7.0.%d", i+1)))
	}
	require.False(t, check(t, "reset-login", "p-x", "10.7.0.50"))

	_, err := client.Reset(context.Background(), &pb.ResetRequest{Login: "reset-login"})
	require.NoError(t, err)

	require.True(t, check(t, "reset-login", "p-y", "10.7.0.51"))
}

func TestResetIP(t *testing.T) {
	for i := range ipLimit {
		require.True(t, check(t, fmt.Sprintf("reset-ip%d", i), fmt.Sprintf("p%d", i), "10.8.0.1"))
	}
	require.False(t, check(t, "reset-ip-x", "p-x", "10.8.0.1"))

	_, err := client.Reset(context.Background(), &pb.ResetRequest{Ip: "10.8.0.1"})
	require.NoError(t, err)

	require.True(t, check(t, "reset-ip-y", "p-y", "10.8.0.1"))
}

func TestResetDoesNotResetPassword(t *testing.T) {
	for i := range passwordLimit {
		require.True(t, check(t, fmt.Sprintf("rp-user%d", i), "reset-password", fmt.Sprintf("10.9.0.%d", i+1)))
	}
	require.False(t, check(t, "rp-user-x", "reset-password", "10.9.0.50"))

	_, err := client.Reset(context.Background(), &pb.ResetRequest{Login: "rp-user-x", Ip: "10.9.0.50"})
	require.NoError(t, err)

	require.False(t, check(t, "rp-user-x", "reset-password", "10.9.0.50"))
}

func TestResetInvalidRequest(t *testing.T) {
	_, err := client.Reset(context.Background(), &pb.ResetRequest{})
	requireCode(t, err, codes.InvalidArgument)
}

func TestBlacklist(t *testing.T) {
	addToBlacklist(t, "10.10.1.0/24")

	require.False(t, check(t, "bl-user", "bl-pass", "10.10.1.5"), "ip in blacklist")
	require.True(t, check(t, "bl-user", "bl-pass", "10.10.2.5"), "ip outside blacklist")

	_, err := client.RemoveFromBlacklist(context.Background(), &pb.RemoveFromBlacklistRequest{Subnet: "10.10.1.0/24"})
	require.NoError(t, err)

	require.True(t, check(t, "bl-user2", "bl-pass2", "10.10.1.5"), "ip removed from blacklist")
}

func TestSubnetIsNormalized(t *testing.T) {
	addToBlacklist(t, "10.11.1.5/25")

	require.False(t, check(t, "norm-user", "norm-pass", "10.11.1.100"))
	require.True(t, check(t, "norm-user", "norm-pass", "10.11.1.200"))

	_, err := client.AddToBlacklist(context.Background(), &pb.AddToBlacklistRequest{Subnet: "10.11.1.0/25"})
	requireCode(t, err, codes.AlreadyExists)
}

func TestSingleIPInList(t *testing.T) {
	addToBlacklist(t, "10.12.0.7")

	require.False(t, check(t, "single-user", "single-pass", "10.12.0.7"))
	require.True(t, check(t, "single-user", "single-pass", "10.12.0.8"))
}

func TestWhitelistIgnoresLimits(t *testing.T) {
	addToWhitelist(t, "10.13.0.0/16")

	for i := range loginLimit + 3 {
		require.True(t, check(t, "wl-user", fmt.Sprintf("p%d", i), "10.13.0.1"))
	}
}

func TestWhitelistWinsOverBlacklist(t *testing.T) {
	addToBlacklist(t, "10.14.0.0/16")
	addToWhitelist(t, "10.14.0.1")

	require.True(t, check(t, "both-user", "both-pass", "10.14.0.1"), "whitelist wins")
	require.False(t, check(t, "both-user", "both-pass", "10.14.0.2"), "only in blacklist")
}

func TestListErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("add twice", func(t *testing.T) {
		addToWhitelist(t, "10.15.0.0/24")
		_, err := client.AddToWhitelist(ctx, &pb.AddToWhitelistRequest{Subnet: "10.15.0.0/24"})
		requireCode(t, err, codes.AlreadyExists)
	})

	t.Run("remove missing", func(t *testing.T) {
		_, err := client.RemoveFromBlacklist(ctx, &pb.RemoveFromBlacklistRequest{Subnet: "10.16.0.0/24"})
		requireCode(t, err, codes.NotFound)

		_, err = client.RemoveFromWhitelist(ctx, &pb.RemoveFromWhitelistRequest{Subnet: "10.16.0.0/24"})
		requireCode(t, err, codes.NotFound)
	})

	t.Run("remove only exact subnet", func(t *testing.T) {
		addToBlacklist(t, "10.17.0.0/16")
		_, err := client.RemoveFromBlacklist(ctx, &pb.RemoveFromBlacklistRequest{Subnet: "10.17.1.0/24"})
		requireCode(t, err, codes.NotFound)
		require.False(t, check(t, "exact-user", "exact-pass", "10.17.1.1"))
	})

	t.Run("bad subnet", func(t *testing.T) {
		for _, subnet := range []string{"", "abc", "10.0.0.0/33", "2001:db8::/32"} {
			_, err := client.AddToBlacklist(ctx, &pb.AddToBlacklistRequest{Subnet: subnet})
			requireCode(t, err, codes.InvalidArgument)
		}
	})
}
