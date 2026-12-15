package steps

import "context"

// StepID identifies a step in events and UIs.
type StepID string

// Step identifiers (install flow then uninstall flow).
const (
	StepPreflight     StepID = "preflight"
	StepDownload      StepID = "download"
	StepInstallBinary StepID = "install-binary"
	StepUser          StepID = "user"
	StepDocker        StepID = "docker"
	StepProxmox       StepID = "proxmox"
	StepEnroll        StepID = "enroll"
	StepSettings      StepID = "settings"
	StepConfig        StepID = "config"
	StepService       StepID = "service"
	StepVerify        StepID = "verify"
	StepSummary       StepID = "summary"

	StepUninstallPreflight StepID = "uninstall-preflight"
	StepStopService        StepID = "stop-service"
	StepRemoveFiles        StepID = "remove-files"
	StepRemoveUser         StepID = "remove-user"
	StepPurgeToken         StepID = "purge-proxmox-token"
	StepUninstallSummary   StepID = "uninstall-summary"
)

// Step is one unit of work of a flow.
type Step struct {
	ID    StepID
	Title string
	// Weight is the step's share of the overall progress bar.
	Weight float64
	// Run performs the step. It must be idempotent: re-running an install
	// must converge to the same state.
	Run func(ctx context.Context, c *Context) error
	// Skip, when non-nil and true, skips the step. It is evaluated right
	// before the step would run, so it may depend on earlier steps' state.
	Skip func(c *Context) bool
	// SkipMessage optionally explains why the step was skipped.
	SkipMessage func(c *Context) string
	// Describe returns a plain-language sentence for the review screen.
	Describe func(c *Context) string
}

// StepInfo is the static description of a step carried by events.
type StepInfo struct {
	ID          StepID
	Title       string
	Weight      float64
	WillSkip    bool   // best-effort prediction made when the plan was built
	Description string // plain-language summary for review screens
}

func (s Step) info(c *Context) StepInfo {
	info := StepInfo{ID: s.ID, Title: s.Title, Weight: s.Weight}
	if s.Skip != nil {
		info.WillSkip = s.Skip(c)
	}
	if s.Describe != nil {
		info.Description = s.Describe(c)
	}
	return info
}
