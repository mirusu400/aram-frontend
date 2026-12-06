package frontend

import (
	"math"
	"strconv"
	"strings"
)

// Experimental widescreen: an optional screen shape the guest framebuffer is
// widened to. The shape is measured from each title's own native height, so a
// 176x220 title and a 240x320 title both come out at the chosen aspect instead
// of one fixed pixel width that would stretch the shorter handset far wider. A
// camera-scrolled title (e.g. an RPG that lays its world out from the
// runtime-reported screen size) fills the extra area with more world; a title
// that hardcodes its layout leaves margins. Height stays at the device-native
// size. The choice takes effect the next time a title is opened.

// widescreenChoices lists the offered screen shapes in dropdown order. The empty
// choice keeps the device-native width (off).
func widescreenChoices() []string {
	return []string{"", "4:3", "3:2", "16:10", "16:9"}
}

// parseGuestAspect splits a "W:H" choice. It reports false for the empty
// (native) choice and for anything that is not two positive integers.
func parseGuestAspect(choice string) (int, int, bool) {
	left, right, found := strings.Cut(choice, ":")
	if !found {
		return 0, 0, false
	}
	x, errX := strconv.Atoi(left)
	y, errY := strconv.Atoi(right)
	if errX != nil || errY != nil || x <= 0 || y <= 0 || x > 64 || y > 64 {
		return 0, 0, false
	}
	return x, y, true
}

// legacyWidescreenHeight is the handset height the earlier fixed-pixel widths
// (320/384/480/640) were tuned for; it turns a saved width back into a shape.
const legacyWidescreenHeight = 320

// normalizeGuestAspect keeps GuestAspect one of the offered shapes and carries a
// fixed-pixel width saved by an earlier build over to the nearest shape.
func (s *Settings) normalizeGuestAspect() {
	if s.GuestAspect == "" && s.GuestWidthOverride > 0 {
		s.GuestAspect = nearestWidescreenChoice(float64(s.GuestWidthOverride) / legacyWidescreenHeight)
	}
	s.GuestWidthOverride = 0
	for _, choice := range widescreenChoices() {
		if s.GuestAspect == choice {
			return
		}
	}
	s.GuestAspect = ""
}

// nearestWidescreenChoice returns the offered shape closest to ratio.
func nearestWidescreenChoice(ratio float64) string {
	best, bestDistance := "", math.Inf(1)
	for _, choice := range widescreenChoices() {
		x, y, ok := parseGuestAspect(choice)
		if !ok {
			continue
		}
		if distance := math.Abs(float64(x)/float64(y) - ratio); distance < bestDistance {
			best, bestDistance = choice, distance
		}
	}
	return best
}

// widescreenLabel returns the localized display label for a screen-shape choice.
func (s *Shell) widescreenLabel(choice string) string {
	if _, _, ok := parseGuestAspect(choice); !ok {
		return s.tr("Off (native width)")
	}
	return choice
}

// widescreenChoiceIndex returns the dropdown index of the current setting.
func (s *Shell) widescreenChoiceIndex(choices []string) int {
	for i, choice := range choices {
		if choice == s.settings.GuestAspect {
			return i
		}
	}
	return 0
}

// currentDisplaySettings maps the saved screen shape to a DisplaySettings the
// backend understands.
func (s *Shell) currentDisplaySettings() DisplaySettings {
	x, y, ok := parseGuestAspect(s.settings.GuestAspect)
	if !ok {
		return DisplaySettings{}
	}
	return DisplaySettings{AspectX: x, AspectY: y}
}

// setGuestAspect selects a guest screen shape and applies it.
func (s *Shell) setGuestAspect(choice string) {
	if _, _, ok := parseGuestAspect(choice); !ok {
		choice = ""
	}
	s.settings.GuestAspect = choice
	s.applyDisplaySettings()
}

// applyDisplaySettings persists the selection and pushes it to the backend. The
// new geometry takes effect the next time a title is opened.
func (s *Shell) applyDisplaySettings() {
	_ = s.settings.save()
	if configurator, ok := s.backend.(DisplayConfigurator); ok {
		if err := configurator.ConfigureDisplay(s.currentDisplaySettings()); err != nil {
			s.setStatus(s.tr("Widescreen: ") + err.Error())
			return
		}
	}
	s.setStatus(s.trf(
		"Widescreen: %s (restart title to apply)",
		s.widescreenLabel(s.settings.GuestAspect),
	))
}
