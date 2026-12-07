package frontend

import "strconv"

type gameRankingResult struct {
	pending *pendingExternalRequest
	page    GameRankingPage
	err     error
}

func (s *Shell) startGameRanking(pending *pendingExternalRequest) {
	backend, ok := s.backend.(GameRankingBackend)
	if !ok {
		pending.failure = s.tr("Virtual network unavailable")
		s.panel = externalRequestPanel(s, pending.request, pending.failure)
		return
	}
	pending.busy = true
	pending.failure = ""
	s.panel = externalRequestPanel(s, pending.request, "")
	results := make(chan gameRankingResult, 1)
	s.rankingResults = results
	go func() {
		page, err := backend.OpenGameRanking(pending.request.Sequence)
		results <- gameRankingResult{pending, page, err}
	}()
}

func (s *Shell) finishGameRanking(result gameRankingResult) {
	s.rankingResults = nil
	pending := result.pending
	if pending != s.pendingExternalRequest || pending.generation != s.frameGeneration {
		return
	}
	pending.busy = false
	if result.err != nil {
		pending.failure = result.err.Error()
		s.panel = externalRequestPanel(s, pending.request, pending.failure)
		return
	}
	s.resetExternalRequestPrompt()
	s.showRankingSection(&result.page, "0")
}

func (s *Shell) showRankingSection(page *GameRankingPage, id string) {
	index, err := strconv.Atoi(id)
	if err != nil || index < 0 || index >= len(page.Sections) {
		return
	}
	section := page.Sections[index]
	panel := &Panel{Kind: "game-rankings", Title: page.Title, Ranking: page, Lines: append([]string{section.Label}, section.Lines...)}
	for i, section := range page.Sections {
		panel.Actions = append(panel.Actions, ToolAction{ID: strconv.Itoa(i), Label: section.Label, Enabled: i != index})
	}
	s.panel = panel
}
