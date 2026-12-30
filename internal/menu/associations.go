package menu

import (
	"maps"
	"slices"
	"strings"
)

// Associations returns the content of mimeinfo.cache, where other programs look up which entries open a type. It takes the texts of entries by their IDs.
func Associations(entries map[string]string) string {
	applications := map[string][]string{}
	for _, id := range slices.Sorted(maps.Keys(entries)) {
		values := section(entries[id], "Desktop Entry")
		if values["Hidden"] == "true" {
			continue
		}
		for _, kind := range list(values["MimeType"]) {
			if !slices.Contains(applications[kind], id) {
				applications[kind] = append(applications[kind], id)
			}
		}
	}
	var text strings.Builder
	text.WriteString("[MIME Cache]\n")
	for _, kind := range slices.Sorted(maps.Keys(applications)) {
		text.WriteString(kind + "=" + strings.Join(applications[kind], ";") + ";\n")
	}
	return text.String()
}
