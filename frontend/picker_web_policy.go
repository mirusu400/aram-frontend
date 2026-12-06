package frontend

import "strings"

// This file holds the browser file-picker policy that does not need
// syscall/js, so the ordinary desktop test run covers it. picker_web.go and
// picker_web_open.go apply it on the web/wasm build.

// webAppleTouchHost reports whether a page runs on an iPhone, iPod touch or
// iPad. Every browser there, Chrome and Firefox included, embeds WebKit's iOS
// file panel, which needs the two workarounds below. iPadOS asks for desktop
// sites by default and then reports a Mac user agent and platform, so a "Mac"
// with a multi-touch screen counts as an iPad.
func webAppleTouchHost(userAgent, platform string, maxTouchPoints int) bool {
	for _, device := range []string{"iPhone", "iPad", "iPod"} {
		if strings.Contains(userAgent, device) || strings.HasPrefix(platform, device) {
			return true
		}
	}
	return platform == "MacIntel" && maxTouchPoints > 1
}

// webFileAccept returns the <input accept> value for the browser file dialog.
//
// iOS WebKit maps each accepted extension to a MIME type and then to a
// uniform type identifier, and it silently drops an extension it cannot map
// (WebKit bug 279606). The Files picker then greys out every file outside the
// remaining types, so an input such as a ".dat" package cannot be chosen at
// all. With no accept value the panel allows any document; the shell inspects
// the selected bytes itself, so iOS gets no filter rather than a wrong one.
func webFileAccept(patterns []string, appleTouch bool) string {
	if appleTouch {
		return ""
	}
	return acceptAttribute(patterns)
}

// acceptAttribute turns glob patterns like "*.dat" into an <input accept>
// value like ".dat,.jar,.zip".
func acceptAttribute(patterns []string) string {
	exts := make([]string, 0, len(patterns))
	seen := make(map[string]bool, len(patterns))
	for _, pattern := range patterns {
		ext := strings.ToLower(strings.TrimPrefix(pattern, "*"))
		if ext == "" || seen[ext] {
			continue
		}
		seen[ext] = true
		exts = append(exts, ext)
	}
	return strings.Join(exts, ",")
}
