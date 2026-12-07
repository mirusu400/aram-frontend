package frontend

import (
	"errors"
	"fmt"
	"io/fs"
	"time"
)

func (s *Shell) consumeResults() {
	for {
		select {
		case result := <-s.rankingResults:
			s.finishGameRanking(result)
		case result := <-s.smsRelayResults:
			s.finishSMSRelay(result)
		case request := <-s.externalOpen:
			s.openRequest(request)
		case message := <-s.externalOpenStatus:
			s.setStatus(message)
		case commandID := <-s.externalCommands:
			s.dispatchCommand(commandID)
		case path := <-s.externalSaveBackups:
			s.dialogOpen = false
			s.state = s.preDialogState
			s.importSaveDataFromPath(path)
		case <-s.externalSelectionCanceled:
			s.dialogOpen = false
			s.state = s.preDialogState
			s.setStatus(s.tr("Selection canceled"))
		case stage := <-s.openStageResults:
			if !s.loading {
				continue // Buffered progress must not overwrite a completed open or its failure.
			}
			switch stage {
			case OpenStageInspecting:
				s.state = FrontendInspecting
				s.setStatus(s.tr("Inspecting selected input..."))
			case OpenStageLoading:
				s.state = FrontendLoading
				s.setStatus(s.tr("Loading selected input..."))
			}
		case entries := <-s.libraryResults:
			s.libraryScanning = false
			s.libraryEntries = entries
		case result := <-s.iconResults:
			s.consumeIconResult(result)
		case result := <-s.pickerResults:
			s.consumePickerResult(result)
		case result := <-s.backendResults:
			s.consumeBackendResult(result)
		case result := <-s.commandResults:
			delete(s.busyCommands, result.command)
			if memoryLifecycleCommand(result.command) && s.panel != nil && s.panel.Tool == ToolMemory {
				s.openToolPanel(ToolMemory)
			}
			if isAudioDiscontinuityCommand(result.command) {
				s.finishAudioDiscontinuity(s.backend.State())
			}
			if result.command == CommandSaveState || result.command == CommandLoadState {
				if result.title == s.input && s.input != nil {
					s.state = s.stableState()
					s.reportStateResult(result)
				}
				continue
			}
			if result.err != nil {
				s.state = frontendStateForError(result.err)
				s.setStatus(s.trf(
					"%s: %s",
					s.backendCommandLabel(result.command),
					result.err.Error(),
				))
				continue
			}
			s.state = s.stableState()
			s.setStatus(s.trf(
				"%s: complete",
				s.backendCommandLabel(result.command),
			))
		case result := <-s.frameRunResults:
			if result.generation != s.frameGeneration {
				continue
			}
			s.frameRunPending = false
			s.frameWorkCount += uint64(result.workFrames)
			s.frameWorkTotal += result.workTotal
			s.frameWorkMax = max(s.frameWorkMax, result.workMax)
			s.audioMu.Lock()
			if s.audioOutput != nil {
				s.audioOutput.sampleFrameWork(result, time.Now())
			}
			s.audioMu.Unlock()
			s.recordPacingSample(
				result.startedAt,
				result.completedAt,
				result.guestAdvanced,
			)
			s.analytics.recordFrame(result, s.now())
			if result.err != nil {
				s.state = frontendStateForError(result.err)
				if s.input != nil {
					s.reportAnalyticsMilestone(s.state, *s.input)
				}
				s.problem = &FrontendProblem{
					State:       s.state,
					Input:       displayNameForInfo(s.input),
					Backend:     s.backendName(),
					Reason:      result.err.Error(),
					Recoverable: true,
				}
				s.setStatus(s.tr("Run frame: ") + result.err.Error())
				s.promptFaultReport(s.problem)
			}
		case reason := <-s.faultReportRequests:
			s.consumeFaultReportRequest(reason)
		case result := <-s.dropResults:
			if result.err != nil {
				s.setStatus(s.tr("Drop: ") + result.err.Error())
				continue
			}
			if result.data != nil {
				s.openRequest(OpenRequest{
					Data:        result.data,
					DisplayName: result.displayName,
				})
				continue
			}
			s.openRequest(OpenRequest{
				Path:        result.path,
				DisplayName: result.displayName,
				Temporary:   result.temporary,
			})
		case result := <-s.artifactResults:
			if result.err != nil {
				s.setStatus(s.trf(
					"%s: %s",
					s.tr(settingValueLabel(result.kind)),
					result.err.Error(),
				))
				continue
			}
			if result.warning != "" {
				s.setStatus(s.trf(
					"%s saved with warning: %s (%s)",
					s.tr(settingValueLabel(result.kind)),
					result.path,
					result.warning,
				))
				s.offerArtifact(result)
				continue
			}
			s.setStatus(s.trf(
				"%s saved: %s",
				s.tr(settingValueLabel(result.kind)),
				result.path,
			))
			s.offerArtifact(result)
		case result := <-s.saveRestoreResults:
			if result.err != nil {
				s.setStatus(s.tr("Restore save: ") + result.err.Error())
				continue
			}
			s.setStatus(s.trf("Save restored from %s", result.name))
		case result := <-s.issueReportResults:
			s.consumeIssueReportResult(result)
		case result := <-s.issueCommentResults:
			s.consumeIssueCommentResult(result)
		case result := <-s.toolResults:
			s.consumeToolResult(result)
		case result := <-s.updateResults:
			s.consumeUpdateResult(result)
		case result := <-s.updateCheckResults:
			s.consumeUpdateCheckResult(result)
		default:
			return
		}
	}
}

func (s *Shell) reportStateResult(result commandResult) {
	var message string
	duration := 3 * time.Second
	if result.err != nil {
		duration = 6 * time.Second
		reason := result.err.Error()
		var pathErr *fs.PathError
		if errors.As(result.err, &pathErr) {
			reason = pathErr.Err.Error()
		}
		if result.command == CommandLoadState && errors.Is(result.err, fs.ErrNotExist) {
			message = s.trf("No saved state in slot %d", result.slot)
		} else if result.command == CommandSaveState {
			message = s.trf("Could not save to slot %d: %s", result.slot, reason)
		} else {
			message = s.trf("Could not load from slot %d: %s", result.slot, reason)
		}
	} else if result.command == CommandSaveState {
		message = s.trf("Saved to slot %d", result.slot)
	} else {
		message = s.trf("Loaded from slot %d", result.slot)
	}
	s.setStatus(message)
	s.stateNotice = message
	s.stateNoticeUntil = s.now().Add(duration)
}

func (s *Shell) consumeBackendResult(result backendResult) {
	s.loading = false
	if result.request.Temporary {
		s.temporaryPath = result.request.Path
	}
	if result.info.DisplayName != "" {
		s.input = &result.info
		s.firmwareSession = result.request.Firmware
		s.selectedPath = result.request.Path
		s.lastOpenRequest = result.request
		if result.request.Path != "" && !result.request.Temporary {
			previous := s.settings.RecentFiles
			s.settings.addRecent(result.request.Path, result.info.DisplayName, result.info.SHA256, result.request.Firmware)
			if err := s.settings.save(); err == nil {
				if store, ok := s.picker.(recentInputStore); ok {
					for _, entry := range previous {
						s.forgetUnusedInput(store, entry.Path)
					}
				}
			} else if store, ok := s.picker.(recentInputStore); ok {
				s.settings.RecentFiles = previous
				s.forgetUnusedInput(store, result.request.Path)
				result.cacheErr = err
			}
		}
	}
	if result.err != nil {
		s.state = frontendStateForError(result.err)
		s.reportAnalyticsMilestone(s.state, result.info)
		s.problem = &FrontendProblem{
			State:       s.state,
			Input:       displayName(result.request),
			Format:      result.info.Format,
			Profile:     result.info.ProfileID,
			Backend:     s.backendName(),
			Reason:      result.err.Error(),
			Recoverable: true,
		}
		var backendError *BackendError
		if errors.As(result.err, &backendError) && backendError.Backend != "" {
			s.problem.Backend = backendError.Backend
		}
		s.setStatus(fmt.Sprintf("%s: %v", displayName(result.request), result.err))
		return
	}

	s.problem = nil
	s.frameGeneration++
	s.frameRunPending = false
	s.state = s.stableState()
	if s.state == FrontendEmpty {
		s.state = FrontendReady
	}
	s.reportAnalyticsMilestone(s.state, result.info)
	s.setStatus(s.trf(
		"Loaded %s | %s | profile %s",
		result.info.DisplayName,
		emptyFallback(result.info.Format, s.tr("unknown")),
		emptyFallback(result.info.ProfileID, s.tr("auto")),
	))
	setPlatformWindowTitle("ARAM - " + result.info.DisplayName)
	if result.cacheErr != nil {
		s.stateNotice = s.tr("Could not save the recent file.")
		s.stateNoticeUntil = s.now().Add(6 * time.Second)
		s.setStatus(s.stateNotice)
	}

	backendState := s.backend.State()
	s.finishAudioDiscontinuity(backendState)
	if (backendState == StateReady || backendState == StatePaused) &&
		s.backend.Supports(CommandStart) {
		s.executeBackend(CommandStart)
	}
}
