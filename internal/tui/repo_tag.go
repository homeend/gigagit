package tui

// repoTag is the repository a confirmation is about, as the workspace
// headings name it: the live member's heading label. "" outside a
// workspace, where there is only one repository to be about. The modal
// draws it as "[<tag>] " before the prompt (decisionState.repo).
func (m Model) repoTag() string {
	if !m.inWorkspace() || m.ws.live < 0 || m.ws.live >= len(m.ws.members) {
		return ""
	}
	return headingLabel(m.ws.members, m.ws.live)
}
