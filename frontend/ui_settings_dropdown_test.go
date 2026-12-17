package frontend

import (
	"image"
	"testing"
)

func TestSettingsDropdownPlacement(t *testing.T) {
	bounds := image.Rect(120, 60, 350, 240)
	for _, tt := range []struct {
		name                string
		buttonY, height     int
		wantTop, wantBottom int
	}{
		{"fits below", 70, 80, 104, 184},
		{"flips above", 190, 80, 108, 188},
		{"scrolls above", 165, 148, 60, 163},
		{"scrolls below", 92, 148, 126, 240},
		{"button clipped at bottom", 230, 80, 148, 228},
	} {
		t.Run(tt.name, func(t *testing.T) {
			button := image.Rect(142, tt.buttonY, 336, tt.buttonY+32)
			want := image.Rect(button.Min.X, tt.wantTop, button.Max.X, tt.wantBottom)
			if got := settingsOptionRect(button, bounds, tt.height); got != want {
				t.Fatalf("popup rectangle = %v, want %v", got, want)
			}
		})
	}
}
