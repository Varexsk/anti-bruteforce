package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/varexsk/anti-bruteforce/internal/cli"
	"github.com/varexsk/anti-bruteforce/internal/server/grpc/pb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	defaultAddr    = "localhost:50051"
	defaultTimeout = 5 * time.Second
	addrEnv        = "ABF_ADDR"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("abf-cli", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	addr := fs.String("addr", envOr(addrEnv, defaultAddr), "service address")
	timeout := fs.Duration("timeout", defaultTimeout, "request timeout")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, cli.Usage)
			return exitOK
		}
		fmt.Fprintf(stderr, "error: %v\n\n%s", err, cli.Usage)
		return exitUsage
	}

	conn, err := grpc.NewClient(*addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitError
	}
	defer func() { _ = conn.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	if err := cli.Run(ctx, pb.NewAntiBruteforceServiceClient(conn), fs.Args(), stdout); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		if errors.Is(err, cli.ErrUsage) {
			fmt.Fprintf(stderr, "\n%s", cli.Usage)
			return exitUsage
		}
		return exitError
	}
	return exitOK
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
