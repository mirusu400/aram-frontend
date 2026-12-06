package frontend

import "testing"

func TestWebAppleTouchHostDetectsEveryIOSBrowser(t *testing.T) {
	for _, tc := range []struct {
		name        string
		userAgent   string
		platform    string
		touchPoints int
		want        bool
	}{
		{
			name:        "iPhone Safari",
			userAgent:   "Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Mobile/15E148 Safari/604.1",
			platform:    "iPhone",
			touchPoints: 5,
			want:        true,
		},
		{
			name:        "iPhone Chrome",
			userAgent:   "Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/138.0 Mobile/15E148 Safari/604.1",
			platform:    "iPhone",
			touchPoints: 5,
			want:        true,
		},
		{
			name:        "iPad desktop-mode Safari",
			userAgent:   "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Safari/605.1.15",
			platform:    "MacIntel",
			touchPoints: 5,
			want:        true,
		},
		{
			name:      "Mac Safari",
			userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Safari/605.1.15",
			platform:  "MacIntel",
			want:      false,
		},
		{
			name:        "Android Chrome",
			userAgent:   "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/138.0 Mobile Safari/537.36",
			platform:    "Linux armv8l",
			touchPoints: 5,
			want:        false,
		},
		{
			name:      "Windows Chrome",
			userAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/138.0 Safari/537.36",
			platform:  "Win32",
			want:      false,
		},
	} {
		if got := webAppleTouchHost(tc.userAgent, tc.platform, tc.touchPoints); got != tc.want {
			t.Errorf("%s: webAppleTouchHost = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestWebFileAcceptLeavesIOSUnfiltered pins the iOS accept policy: WebKit's
// iOS panel drops extensions it cannot map to a type and greys out the rest of
// the files, so an iOS host must not receive the extension filter at all.
func TestWebFileAcceptLeavesIOSUnfiltered(t *testing.T) {
	patterns := wipiPackagePatterns()
	if got := webFileAccept(patterns, true); got != "" {
		t.Fatalf("iOS accept = %q, want no filter", got)
	}
	if got, want := webFileAccept(patterns, false), ".dat,.jar,.zip"; got != want {
		t.Fatalf("desktop accept = %q, want %q", got, want)
	}
}
