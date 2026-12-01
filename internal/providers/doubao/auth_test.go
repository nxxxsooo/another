package doubao

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestKeychainFailureReason(t *testing.T) {
	tests := []struct {
		name   string
		code   int
		stderr string
		want   string
	}{
		{name: "missing exit", code: 44, want: "open Doubao and sign in"},
		{name: "missing stderr", code: 1, stderr: "The specified item could not be found in the keychain.", want: "open Doubao and sign in"},
		{name: "interaction exit", code: 36, want: "unlock the login keychain"},
		{name: "interaction stderr", code: 1, stderr: "User interaction is not allowed.", want: "unlock the login keychain"},
		{name: "locked stderr", code: 1, stderr: "The keychain is locked.", want: "unlock the login keychain"},
		{name: "denied exit", code: 51, want: "allow access when macOS asks"},
		{name: "denied stderr", code: 1, stderr: "Authorization denied.", want: "allow access when macOS asks"},
		{name: "canceled exit", code: 128, want: "allow access when macOS asks"},
		{name: "canceled stderr", code: 1, stderr: "User canceled the operation.", want: "allow access when macOS asks"},
		{name: "unknown stderr", code: 1, stderr: "raw diagnostic", want: "could not read the Keychain item"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := keychainFailureReason(tt.code, tt.stderr)
			if !strings.Contains(got, tt.want) || (tt.stderr != "" && strings.Contains(got, tt.stderr)) {
				t.Fatalf("reason = %q, want %q without raw stderr", got, tt.want)
			}
		})
	}
}

func TestKeychainReadErrorPreservesContext(t *testing.T) {
	tests := []struct {
		name    string
		context func() (context.Context, context.CancelFunc)
		want    error
	}{
		{
			name: "canceled",
			context: func() (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx, cancel
			},
			want: context.Canceled,
		},
		{
			name: "deadline",
			context: func() (context.Context, context.CancelFunc) {
				return context.WithDeadline(context.Background(), time.Unix(0, 0))
			},
			want: context.DeadlineExceeded,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := tt.context()
			defer cancel()
			if err := keychainReadError(ctx, &exec.ExitError{}); !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestKeychainReadErrorKeepsStatusWithoutStderr(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// An unknown test flag gives us a real ProcessState on every platform.
	_, err = exec.Command(executable, "-test.unknown-keychain-flag").Output()
	var raw *exec.ExitError
	if !errors.As(err, &raw) || raw.ExitCode() != 2 {
		t.Fatalf("fixture failed to produce exit status 2: %v", err)
	}
	raw.Stderr = []byte("The keychain is locked.\nprivate diagnostic")
	got := keychainReadError(context.Background(), raw)
	if want := "read Doubao Safe Storage: Keychain interaction unavailable; unlock the login keychain (exit status 2)"; got.Error() != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
	var status *exec.ExitError
	if !errors.As(got, &status) || status.ExitCode() != 2 || len(status.Stderr) != 0 {
		t.Fatal("wrapped error must keep only the process status")
	}
}
