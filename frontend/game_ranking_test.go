package frontend

import (
	"errors"
	"testing"
)

type gameRankingTestBackend struct {
	externalRequestTestBackend
	fail bool
}

func (b *gameRankingTestBackend) OpenGameRanking(sequence uint64) (GameRankingPage, error) {
	if b.fail {
		return GameRankingPage{}, errors.New("offline")
	}
	b.ClearExternalRequests(sequence)
	return GameRankingPage{"Rankings", []GameRankingSection{{"Easy", []string{"100"}}, {"Hard", []string{"5"}}}}, nil
}

func TestGameRankingPageRetriesAndSwitchesDifficultyInsideShell(t *testing.T) {
	b := &gameRankingTestBackend{fail: true}
	b.requests = []ExternalRequest{{Sequence: 19, Kind: ExternalRequestRanking, Target: "http://game.invalid/score"}}
	s := externalRequestTestShell(b)
	s.openGuestURL = func(string) error { t.Fatal("opened system browser"); return nil }
	s.syncExternalRequests()
	if !s.panel.Busy {
		t.Fatal("loading panel is idle")
	}
	s.finishGameRanking(<-s.rankingResults)
	if len(b.cleared) != 0 || s.panel.Busy || len(s.panel.Actions) != 1 || s.panel.Actions[0].ID != "ranking" {
		t.Fatal("failed request cannot be retried")
	}
	b.fail = false
	s.executeExternalRequestAction("ranking")
	s.finishGameRanking(<-s.rankingResults)
	if len(b.cleared) != 1 || s.pendingExternalRequest != nil || s.panel.Ranking == nil || s.panel.Lines[1] != "100" {
		t.Fatalf("opened page: %+v", s.panel)
	}
	s.showRankingSection(s.panel.Ranking, "1")
	if s.panel.Lines[1] != "5" || s.panel.Actions[1].Enabled {
		t.Fatal("failed to switch section")
	}
	if err := s.releaseCurrentInput(true); err != nil || s.panel != nil {
		t.Fatalf("closed title left its ranking visible: panel=%+v, err=%v", s.panel, err)
	}
}
