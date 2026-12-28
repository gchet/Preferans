package app

import (
	"strings"
	"testing"
)

func TestWhatsNew(t *testing.T) {
	body := "[ru]\r\n- Новое\r\n[uk]\r\n- Нове\r\n\r\nWindows: Preferans.exe.\r\nAndroid: Preferans.apk."
	for language, want := range map[string]string{"ru": "- Новое", "uk": "- Нове", "en": "- Новое"} {
		if got := whatsNew(body, language); got != want {
			t.Errorf("%s: %q", language, got)
		}
	}
	if got := whatsNew("Версия 2.0.40: исправления.\n\nWindows: x", "en"); got != "Версия 2.0.40: исправления." {
		t.Errorf("without sections: %q", got)
	}
	if got := []rune(whatsNew(strings.Repeat("а", 5000), "ru")); len(got) != whatsNewLimit+1 {
		t.Errorf("long text: %d", len(got))
	}
}
