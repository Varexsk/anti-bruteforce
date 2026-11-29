package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/varexsk/anti-bruteforce/internal/cli"
)

func TestRunExitCodes(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "global help flag", args: []string{"-h"}, wantCode: exitOK, wantStdout: cli.Usage},
		{name: "help command", args: []string{"help"}, wantCode: exitOK, wantStdout: cli.Usage},
		{name: "no command", args: nil, wantCode: exitUsage, wantStderr: "command is required"},
		{name: "unknown command", args: []string{"greylist"}, wantCode: exitUsage, wantStderr: `unknown command "greylist"`},
		{name: "unknown global flag", args: []string{"-port", "1"}, wantCode: exitUsage, wantStderr: "-port"},
		{name: "bad timeout", args: []string{"-timeout", "soon", "help"}, wantCode: exitUsage, wantStderr: "timeout"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := run(tt.args, &stdout, &stderr)

			require.Equal(t, tt.wantCode, code, "stderr: %s", stderr.String())
			if tt.wantStdout != "" {
				require.Equal(t, tt.wantStdout, stdout.String())
			}
			if tt.wantStderr != "" {
				require.Contains(t, stderr.String(), tt.wantStderr)
				require.Contains(t, stderr.String(), "Usage:", "usage errors must print help")
			}
		})
	}
}

func TestEnvOr(t *testing.T) {
	t.Setenv(addrEnv, "")
	require.Equal(t, defaultAddr, envOr(addrEnv, defaultAddr))

	t.Setenv(addrEnv, "abf:50051")
	require.Equal(t, "abf:50051", envOr(addrEnv, defaultAddr))
}
