package version

import "testing"

func TestCurrent(t *testing.T) {
	originalVersion, originalCommit, originalDate := Version, Commit, Date
	t.Cleanup(func() {
		Version, Commit, Date = originalVersion, originalCommit, originalDate
	})

	Version = "v0.1.0"
	Commit = "0123456789ab"
	Date = "2026-07-27T16:00:00Z"

	const want = "sbx v0.1.0 commit=0123456789ab date=2026-07-27T16:00:00Z"
	if got := Current(); got != want {
		t.Fatalf("Current() = %q, want %q", got, want)
	}
}
