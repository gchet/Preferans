package app

import (
	"regexp"
	"strings"
)

const whatsNewLimit = 1200

var notesLanguage = regexp.MustCompile(`^\[(ru|uk|en)\]$`)

// whatsNew makes the short list for the update question out of the release description.
// Lines "[ru]", "[uk]" and "[en]" open the text for a language; without them the whole
// description is shown. The closing lines about the files of the release are left out.
func whatsNew(body, language string) string {
	sections := map[string][]string{}
	current := ""
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if m := notesLanguage.FindStringSubmatch(line); m != nil {
			current = m[1]
			continue
		}
		if strings.HasPrefix(line, "Windows:") || strings.HasPrefix(line, "Android:") {
			break
		}
		if line != "" {
			sections[current] = append(sections[current], line)
		}
	}
	lines := sections[language]
	if len(lines) == 0 {
		lines = sections["ru"]
	}
	if len(lines) == 0 {
		lines = sections[""]
	}
	text := []rune(strings.Join(lines, "\n"))
	if len(text) > whatsNewLimit {
		return strings.TrimSpace(string(text[:whatsNewLimit])) + "…"
	}
	return string(text)
}
