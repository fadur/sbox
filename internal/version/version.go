// Package version provides build information for Sbox binaries.
package version

import "fmt"

var (
	// Version is set to a release version at build time.
	Version = "dev"
	// Commit is set to the source commit at build time.
	Commit = ""
	// Date is set to the build timestamp at build time.
	Date = ""
)

// Current returns a human-readable version string.
func Current() string {
	details := ""
	if Commit != "" {
		details = fmt.Sprintf(" commit=%s", Commit)
	}
	if Date != "" {
		details += fmt.Sprintf(" date=%s", Date)
	}
	return fmt.Sprintf("sbx %s%s", Version, details)
}
