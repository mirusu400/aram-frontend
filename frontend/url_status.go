package frontend

// urlAwaitsTap reports whether the link ARAM just opened is still waiting on
// a browser tap prompt; tests replace it.
var urlAwaitsTap = platformURLAwaitsTap

// setOpenedURLStatus reports an opened link, unless the browser blocked it
// and ARAM's tap prompt is still waiting for the user to open it.
func (s *Shell) setOpenedURLStatus(opened string) {
	if urlAwaitsTap() {
		s.setStatus(s.tr("The browser needs another tap to open the link."))
		return
	}
	s.setStatus(opened)
}
