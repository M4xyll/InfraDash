package steps

// planFor returns the ordered steps of a flow (agent-protocol.md §8).
func planFor(m Mode) []Step {
	switch m {
	case ModeUninstall:
		return []Step{
			uninstallPreflightStep(),
			stopServiceStep(),
			removeFilesStep(),
			removeUserStep(),
			purgeTokenStep(false),
			uninstallSummaryStep(),
		}
	case ModePurgeToken:
		return []Step{
			uninstallPreflightStep(),
			purgeTokenStep(true),
			uninstallSummaryStep(),
		}
	default:
		return []Step{
			preflightStep(),
			downloadStep(),
			installBinaryStep(),
			userStep(),
			dockerStep(),
			// Enrollment comes before the Proxmox token: a failed --reenroll
			// must leave the token the running agent uses untouched.
			enrollStep(),
			proxmoxStep(),
			settingsStep(),
			configStep(),
			serviceStep(),
			verifyStep(),
			summaryStep(),
		}
	}
}
