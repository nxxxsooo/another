package opencodeunified_test

import (
	"os"
	"testing"
)

// TestMain keeps the delete guard from reading the session of the agent that
// happens to be running the tests.
func TestMain(m *testing.M) {
	_ = os.Unsetenv("OPENCODE_SESSION_ID")
	os.Exit(m.Run())
}
