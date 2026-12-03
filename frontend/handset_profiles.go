package frontend

import (
	"maps"
	"slices"
	"strings"
)

type VirtualHandsetProfilesBackend interface {
	VirtualHandsetProfilesAvailable() bool
	VirtualHandsetProfiles() (map[string]string, error)
	SelectVirtualHandsetProfile(name string, create bool) error
}

const handsetProfilesPanelKind = "handset-profiles"

func (s *Shell) hasHandsetProfiles() bool {
	b, ok := s.backend.(VirtualHandsetProfilesBackend)
	return ok && b.VirtualHandsetProfilesAvailable()
}

func (s *Shell) canChangeHandsetProfile() bool {
	return s.input == nil && !s.loading
}

func (s *Shell) openHandsetProfiles() {
	b, ok := s.backend.(VirtualHandsetProfilesBackend)
	if !ok || !s.canChangeHandsetProfile() {
		return
	}
	panel := &Panel{Kind: handsetProfilesPanelKind, Title: "Handset Profiles", FieldValues: make(map[string]string)}
	s.panel = panel
	profiles, err := b.VirtualHandsetProfiles()
	if err != nil {
		panel.Lines = []string{s.tr(err.Error())}
		return
	}
	number := s.virtualHandsetNumber()
	current := s.tr("Temporary handset")
	names := slices.Sorted(maps.Keys(profiles))
	if len(names) != 0 {
		selected := names[0]
		var options []ToolFieldOption
		for _, name := range names {
			options = append(options, ToolFieldOption{Value: name, Label: name + " (" + profiles[name] + ")"})
			if profiles[name] == number {
				selected, current = name, name
			}
		}
		panel.Fields = append(panel.Fields, ToolField{ID: "existing", Label: "Saved handsets", Value: selected, Options: options})
		panel.FieldValues["existing"] = selected
		panel.Actions = append(panel.Actions, ToolAction{ID: "use", Label: "Use profile", Enabled: true})
	}
	panel.Lines = []string{s.trf("Current handset: %s (%s)", current, number)}
	panel.Fields = append(panel.Fields, ToolField{ID: "new", Label: "New profile name"})
	panel.Actions = append(panel.Actions, ToolAction{ID: "create", Label: "Create profile", Enabled: true})
}

func (s *Shell) selectHandsetProfile(panel *Panel, action string) {
	if s.panel != panel || !s.canChangeHandsetProfile() {
		return
	}
	b, ok := s.backend.(VirtualHandsetProfilesBackend)
	if !ok {
		return
	}
	name := panel.FieldValues["existing"]
	create := action == "create"
	if create {
		name = strings.TrimSpace(panel.FieldValues["new"])
	}
	if err := b.SelectVirtualHandsetProfile(name, create); err != nil {
		panel.Lines = []string{s.tr(err.Error())}
		return
	}
	s.panel = nil
	s.setStatus(s.trf("Current handset: %s (%s)", name, s.virtualHandsetNumber()))
}
