package omp_test

import (
	"fmt"
	"io"
	"os"
	"testing"
)

func TestOMPLockHelperProcess(t *testing.T) {
	if os.Getenv("ANOTHER_OMP_LOCK_HELPER") != "1" {
		return
	}
	release, err := holdTestLock(os.Getenv("ANOTHER_OMP_LOCK_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	_, _ = fmt.Fprintln(os.Stdout, "locked")
	_, _ = io.ReadAll(os.Stdin)
}
