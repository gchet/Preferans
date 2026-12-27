package config

import (
	_ "embed"
	"encoding/json"
)

//go:embed banter.json
var banterJSON []byte

// language -> situation key -> lines
var banter map[string]map[string][]string

func init() {
	if err := json.Unmarshal(banterJSON, &banter); err != nil {
		panic(err)
	}
}

// Banter returns the ready table remarks for a situation.
func Banter(language, key string) []string {
	if language != "en" && language != "uk" {
		language = "ru"
	}
	return banter[language][key]
}

// BanterKeys lists the situations known to a language.
func BanterKeys(language string) []string {
	keys := make([]string, 0, len(banter[language]))
	for key := range banter[language] {
		keys = append(keys, key)
	}
	return keys
}
