package util

import "testing"

func TestSQLiteDSNEscapesAWindowsDrivePath(t *testing.T) {
	got := SQLiteDSN("C:/Users/a b/#1/100%/x.db", "mode=ro")
	want := "file:///C:/Users/a%20b/%231/100%25/x.db?mode=ro"
	if got != want {
		t.Fatalf("dsn = %q, want %q", got, want)
	}
}
