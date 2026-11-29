// Package cli — команды abf-cli.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/varexsk/anti-bruteforce/internal/server/grpc/pb"
	"google.golang.org/grpc/status"
)

var ErrUsage = errors.New("usage error")

const Usage = `Usage: abf-cli [-addr ADDRESS] COMMAND

Commands:
  reset -login LOGIN -ip IP      reset limits (you can pass only one)
  blacklist add SUBNET           add to blacklist
  blacklist remove SUBNET        remove from blacklist
  whitelist add SUBNET           add to whitelist
  whitelist remove SUBNET        remove from whitelist
  check -login LOGIN -password PASSWORD -ip IP
                                 test a login attempt
  help                           show this help

Examples:
  abf-cli blacklist add 192.1.1.0/25
  abf-cli whitelist add 10.0.0.1
  abf-cli reset -login admin

Options:
  -addr      server address (default: localhost:50051)
  -timeout   request timeout (default: 5s)
`

const (
	cmdReset  = "reset"
	cmdCheck  = "check"
	cmdHelp   = "help"
	listBlack = "blacklist"
	listWhite = "whitelist"

	actionAdd    = "add"
	actionRemove = "remove"
)

// Run выполняет одну команду.
func Run(ctx context.Context, client pb.AntiBruteforceServiceClient, args []string, out io.Writer) error {
	if len(args) == 0 {
		return usagef("command is required")
	}

	cmd, rest := args[0], args[1:]
	switch cmd {
	case cmdReset:
		return reset(ctx, client, rest, out)
	case listBlack, listWhite:
		return manageList(ctx, client, cmd, rest, out)
	case cmdCheck:
		return check(ctx, client, rest, out)
	case cmdHelp:
		_, err := fmt.Fprint(out, Usage)
		return err
	default:
		return usagef("unknown command %q", cmd)
	}
}

func reset(ctx context.Context, client pb.AntiBruteforceServiceClient, args []string, out io.Writer) error {
	fs := newFlagSet(cmdReset)
	login := fs.String("login", "", "login whose bucket to reset")
	ip := fs.String("ip", "", "ip whose bucket to reset")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *login == "" && *ip == "" {
		return usagef("reset: -login or -ip is required")
	}

	if _, err := client.Reset(ctx, &pb.ResetRequest{Login: *login, Ip: *ip}); err != nil {
		return rpcError(err)
	}

	_, err := fmt.Fprintf(out, "buckets reset: login=%q ip=%q\n", *login, *ip)
	return err
}

func manageList(
	ctx context.Context, client pb.AntiBruteforceServiceClient, list string, args []string, out io.Writer,
) error {
	if len(args) != 2 {
		return usagef("%s: expected add|remove SUBNET", list)
	}
	action, subnet := args[0], args[1]

	var err error
	switch list + " " + action {
	case listBlack + " " + actionAdd:
		_, err = client.AddToBlacklist(ctx, &pb.AddToBlacklistRequest{Subnet: subnet})
	case listBlack + " " + actionRemove:
		_, err = client.RemoveFromBlacklist(ctx, &pb.RemoveFromBlacklistRequest{Subnet: subnet})
	case listWhite + " " + actionAdd:
		_, err = client.AddToWhitelist(ctx, &pb.AddToWhitelistRequest{Subnet: subnet})
	case listWhite + " " + actionRemove:
		_, err = client.RemoveFromWhitelist(ctx, &pb.RemoveFromWhitelistRequest{Subnet: subnet})
	default:
		return usagef("%s: unknown action %q, expected add or remove", list, action)
	}
	if err != nil {
		return rpcError(err)
	}

	verb := "added to"
	if action == actionRemove {
		verb = "removed from"
	}
	_, err = fmt.Fprintf(out, "%s %s %s\n", subnet, verb, list)
	return err
}

func check(ctx context.Context, client pb.AntiBruteforceServiceClient, args []string, out io.Writer) error {
	fs := newFlagSet(cmdCheck)
	login := fs.String("login", "", "login")
	password := fs.String("password", "", "password")
	ip := fs.String("ip", "", "client ip")
	if err := parse(fs, args); err != nil {
		return err
	}

	resp, err := client.Check(ctx, &pb.CheckRequest{Login: *login, Password: *password, Ip: *ip})
	if err != nil {
		return rpcError(err)
	}

	result := "allowed"
	if !resp.GetOk() {
		result = "denied"
	}
	_, err = fmt.Fprintln(out, result)
	return err
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		return usagef("%s: %v", fs.Name(), err)
	}
	if fs.NArg() > 0 {
		return usagef("%s: unexpected arguments %q", fs.Name(), fs.Args())
	}
	return nil
}

func rpcError(err error) error {
	st := status.Convert(err)
	return fmt.Errorf("%s: %s", st.Code(), st.Message())
}

func usagef(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrUsage, fmt.Sprintf(format, args...))
}
