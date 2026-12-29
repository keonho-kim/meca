// Purpose: Keep managed Chrome launches independent of OS credentials and sync.
// Pattern: Shared launch policy.
// Usage: Both the interactive helper and document renderer take these arguments.
// Related: internal/tools/browser/start.go, internal/tools/browser/chromium/process_unix.go.
package chromium

func IsolationArgs() []string {
	// Both controllers create their own blank page. A Chrome startup tab
	// can otherwise finish navigating after the first requested navigation.
	return []string{"--no-startup-window", "--no-first-run", "--no-default-browser-check", "--disable-background-networking", "--password-store=basic", "--use-mock-keychain", "--disable-sync"}
}
