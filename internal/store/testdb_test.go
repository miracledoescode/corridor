package store

import (
	"net/url"
	"os"
	"testing"
)

// testDBURL returns TEST_DB_URL, skipping the test when it is unset.
// WHY the host check: these tests run migrations and DELETE/UPDATE rows.
// A prod URL pasted into TEST_DB_URL must fail loudly, never touch prod.
func testDBURL(t *testing.T) string {
	t.Helper()
	raw := os.Getenv("TEST_DB_URL")
	if raw == "" {
		t.Skip("TEST_DB_URL not set")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("TEST_DB_URL unparseable: %v", err)
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return raw
	}
	t.Fatalf("TEST_DB_URL host %q is not local; refusing to run destructive tests", u.Hostname())
	return ""
}
