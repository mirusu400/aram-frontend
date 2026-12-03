package frontend

import (
	"errors"
	"fmt"
	"image"
	"testing"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
)

type profileTestBackend struct {
	numberedHandsetBackend
	profiles map[string]string
}

func TestKoreanHandsetProfileControls(t *testing.T) {
	for _, size := range []image.Point{{320, 480}, {320, 640}, {390, 844}, {480, 320}, {960, 720}} {
		t.Run(fmt.Sprintf("%dx%d", size.X, size.Y), func(t *testing.T) {
			isolateSettledSettings(t)
			b := &profileTestBackend{numberedHandsetBackend{number: "02"}, map[string]string{"친구 폰": "01"}}
			s := NewShell(b, nil, "")
			s.settings.Language = string(LanguageKorean)
			width, height := s.Layout(size.X, size.Y)
			screen := ebiten.NewImage(width, height)
			defer screen.Deallocate()
			open := func() map[string]*widget.Button {
				t.Helper()
				s.dispatchCommand("tools.handset_profiles")
				view := s.interfaceUI
				view.sync(s)
				view.ui.Update()
				s.Draw(screen)
				window := view.panelWindow.GetContainer().(*widget.Container)
				buttons := make(map[string]*widget.Button)
				var visit func(*widget.Container)
				visit = func(parent *widget.Container) {
					for _, child := range parent.Children() {
						switch w := child.(type) {
						case *widget.Container:
							visit(w)
						case *widget.Button:
							buttons[w.Text().Label] = w
						}
					}
				}
				visit(window)
				viewport := image.Rect(0, 0, width, height)
				var occupied []image.Rectangle
				check := func(label string, rect image.Rectangle) {
					t.Helper()
					if rect.Empty() || !rect.In(viewport) || !rect.In(window.GetWidget().Rect) {
						t.Fatalf("%s at %v outside window %v / viewport %v", label, rect, window.GetWidget().Rect, viewport)
					}
					for _, other := range occupied {
						if rect.Overlaps(other) {
							t.Fatalf("%s at %v overlaps %v", label, rect, other)
						}
					}
					occupied = append(occupied, rect)
				}
				for _, label := range []string{"프로필 만들기", "프로필 사용", "닫기"} {
					if buttons[label] == nil {
						t.Fatalf("missing %q in %v", label, buttons)
					}
					check(label, buttons[label].GetWidget().Rect)
				}
				check("name", view.panelTextInputs["new"].GetWidget().Rect)
				check("profiles", view.panelDropdowns["existing"].GetWidget().Rect)
				return buttons
			}
			buttons := open()
			s.interfaceUI.panelTextInputs["new"].setTextValue("내 폰")
			s.interfaceUI.ui.Update()
			buttons["프로필 만들기"].Click()
			s.interfaceUI.ui.Update()
			if b.profiles["내 폰"] != "02" {
				t.Fatal("typed profile was not created")
			}
			buttons = open()
			for _, option := range s.panel.Fields[0].Options {
				if option.Value == "친구 폰" {
					s.interfaceUI.panelDropdowns["existing"].SetSelectedEntry(option)
				}
			}
			s.interfaceUI.ui.Update()
			buttons["프로필 사용"].Click()
			s.interfaceUI.ui.Update()
			if b.number != "01" {
				t.Fatal("dropdown selection was not applied")
			}
		})
	}
}

func (*profileTestBackend) VirtualHandsetProfilesAvailable() bool { return true }
func (b *profileTestBackend) VirtualHandsetProfiles() (map[string]string, error) {
	return b.profiles, nil
}
func (b *profileTestBackend) SelectVirtualHandsetProfile(name string, create bool) error {
	if name == "" {
		return errors.New("missing name")
	}
	if create {
		b.profiles[name] = b.number
	} else {
		b.number = b.profiles[name]
	}
	return nil
}

func TestSelectHandsetProfilesBeforeOpeningGame(t *testing.T) {
	b := &profileTestBackend{numberedHandsetBackend{number: "02"}, map[string]string{"친구 폰": "01"}}
	s := &Shell{backend: b, menus: defaultMenus()}
	cmd, ok := s.findCommand("tools.handset_profiles")
	if !ok || !cmd.IsEnabled(s) {
		t.Fatal("profiles unavailable at startup")
	}
	s.dispatchCommand(cmd.ID)
	p := s.panel
	if p.Kind != handsetProfilesPanelKind || p.FieldValues["existing"] != "친구 폰" {
		t.Fatalf("missing existing profile: %+v", p)
	}
	s.selectHandsetProfile(p, "create")
	if s.panel != p || p.Lines[0] != "missing name" {
		t.Fatal("creation error dismissed")
	}
	p.FieldValues["new"] = "내 폰"
	s.selectHandsetProfile(p, "create")
	if s.panel != nil || b.profiles["내 폰"] != "02" {
		t.Fatal("failed to save named handset")
	}
	s.dispatchCommand(cmd.ID)
	if s.panel.FieldValues["existing"] != "내 폰" {
		t.Fatal("current profile not selected")
	}
	s.panel.FieldValues["existing"] = "친구 폰"
	s.selectHandsetProfile(s.panel, "use")
	if b.number != "01" {
		t.Fatal("profile selection did not change handset number")
	}
	s.input = &InputInfo{}
	if cmd.IsEnabled(s) {
		t.Fatal("can switch a running title's handset")
	}
}
