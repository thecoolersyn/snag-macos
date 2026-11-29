package winapi

// AfterExitAction describes one operation to perform after the app exits.
// Callers pass a path and a kind, never shell text, so no caller can inject
// shell metacharacters into the launch/cleanup command.
type AfterExitAction struct {
	Kind string
	Path string
}

const (
	AfterExitLaunch     = "launch"
	AfterExitRemoveDir  = "rmdir"
	AfterExitRemoveFile = "remove"
)
