//go:build integration

// Package integration тесты методов API на запущенном сервисе.
package integration

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/varexsk/anti-bruteforce/internal/server/grpc/pb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	loginLimit    = 3
	passwordLimit = 5
	ipLimit       = 10
	interval      = 3 * time.Second
)

var client pb.AntiBruteforceServiceClient

func TestMain(m *testing.M) {
	addr := os.Getenv("ABF_ADDR")
	if addr == "" {
		addr = "localhost:50051"
	}

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	client = pb.NewAntiBruteforceServiceClient(conn)

	if err := waitForService(30 * time.Second); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	code := m.Run()
	_ = conn.Close()
	os.Exit(code)
}

func waitForService(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_, err := client.Reset(ctx, &pb.ResetRequest{Login: "ready-check"})
		cancel()
		if err == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("service is not ready after %s", timeout)
}
