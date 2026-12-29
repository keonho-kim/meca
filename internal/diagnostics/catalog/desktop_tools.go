// Purpose: Keep GUI runtime failures actionable without leaking window or form contents.
// Pattern: Shared diagnostic messages.
// Usage: The desktop adapter reports classifications, never raw helper stderr.
// Related: internal/tools/desktop, internal/runtime/surface.
package catalog

const (
	ExtensionDownload    Message = "runtime download returned HTTP %d"
	ExtensionSize        Message = "runtime archive exceeds the download limit"
	ExtensionIntegrity   Message = "runtime archive checksum does not match the pinned release"
	SurfaceOutput        Message = "native GUI helper exceeded its capture budget"
	SurfaceBusy          Message = "GUI capacity is held by a dependent workflow"
	SurfaceFrame         Message = "invalid or oversized window capture"
	DesktopHelperMissing Message = "desktop helper missing or changed; run meca install --ext desktop"
	DesktopUnsupported   Message = "desktop environment unavailable on this platform or invalid MECA_DESKTOP selection"
	DesktopUnavailable   Message = "desktop is unavailable for this request or scope"
	DesktopLinux         Message = "isolated display requires Xvfb, dbus-daemon, AT-SPI and a working X11 app"
	DesktopFailure       Message = "desktop %s failed (%s); inspect the window before retrying a change"
	DesktopWorker        Message = "Windows worker: %s"
	DesktopDenied        Message = "desktop access denied; check platform accessibility permissions or whether the action requires foreground input"
	DesktopWindow        Message = "window is unavailable or has changed; list windows and take a new snapshot"
	DesktopTarget        Message = "select a current window or an element from its latest snapshot"
	DesktopPath          Message = "launch requires a project executable in an unused desktop session"
	DesktopLimit         Message = "desktop response exceeded the capture limit; inspect an interactive subtree"
	DesktopVM            Message = "isolated guest is not ready; check the prepared template and guest permissions"
	DesktopCapacity      Message = "MECA_DESKTOP_MAX_SESSIONS must be a positive integer"
	DesktopInstalled     Message = "Desktop helper installed: %s (activation is separate from OS permissions)"
)
