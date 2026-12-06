package frontend

import "testing"

func TestOpenedLinkStatusWaitsForTheBrowserTapPrompt(t *testing.T) {
	previousAwaits, previousOpen := urlAwaitsTap, openExternalURL
	t.Cleanup(func() { urlAwaitsTap, openExternalURL = previousAwaits, previousOpen })
	openExternalURL = func(string) error { return nil }

	cases := []struct {
		name   string
		opened string
		open   func(*Shell)
	}{
		{"documentation", "Opened ARAM documentation", (*Shell).openDocumentation},
		{"created issue", "Opened GitHub issue", func(s *Shell) {
			s.panel = &Panel{Kind: "issue-report", FieldValues: map[string]string{
				issueReportIssueURLField: "https://example.invalid/issues/1",
			}}
			s.openCreatedIssue()
		}},
		{"issue draft", "Opened GitHub issue draft", func(s *Shell) {
			s.panel = &Panel{Kind: "issue-report", FieldValues: map[string]string{
				issueReportDraftURLField: "https://example.invalid/issues/new",
			}}
			s.reopenPreparedIssueDraft()
		}},
		{"guest link", "Opened external link", func(s *Shell) {
			backend := &externalRequestTestBackend{requests: []ExternalRequest{{
				Sequence: 1,
				Kind:     ExternalRequestBrowser,
				Target:   "https://example.invalid/guest",
			}}}
			s.backend = backend
			s.openGuestURL = func(string) error { return nil }
			s.syncExternalRequests()
			s.executeExternalRequestAction("open")
			if len(backend.cleared) != 1 {
				t.Fatalf("guest link request was not acknowledged: %v", backend.cleared)
			}
		}},
	}
	for _, awaits := range []bool{false, true} {
		urlAwaitsTap = func() bool { return awaits }
		for _, tc := range cases {
			shell := externalRequestTestShell(NullBackend{})
			tc.open(shell)
			want := tc.opened
			if awaits {
				want = "The browser needs another tap to open the link."
			}
			if shell.status != want {
				t.Fatalf("%s (awaits tap %v): status = %q, want %q", tc.name, awaits, shell.status, want)
			}
		}
	}

	urlAwaitsTap = func() bool { return true }
	shell := externalRequestTestShell(NullBackend{})
	shell.settings.Language = string(LanguageKorean)
	shell.openDocumentation()
	if want := "링크를 열려면 한 번 더 탭해 주세요."; shell.status != want {
		t.Fatalf("Korean status = %q, want %q", shell.status, want)
	}
}
