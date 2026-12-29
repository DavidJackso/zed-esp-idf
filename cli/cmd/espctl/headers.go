package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Only index declarations in public ESP-IDF headers. clangd is still the
// source of completions, types, documentation, and any native include edits.
var prototype = regexp.MustCompile(`(?m)^[ \t]*(?:[a-zA-Z_]\w*[ \t*]+)+([a-z]\w*)[ \t]*\([^;{}]*\)[ \t]*;`)
var apiName = regexp.MustCompile(`^(esp_|nvs_|gpio_|uart_|i2c_|spi_|ledc_|i2s_|gptimer_|rmt_|adc_|dac_|pcnt_|mcpwm_|httpd_)`)

type apiHeader struct{ name, component string }

func (p *project) apiHeaders() map[string]apiHeader {
	index := make(map[string]apiHeader)
	for name, c := range p.Components {
		if c.Dir != filepath.Join(p.SDK, "components", name) || !componentName.MatchString(name) {
			continue
		}
		for _, inc := range c.Includes {
			dir := absolute(c.Dir, inc)
			if dir != filepath.Join(c.Dir, "include") {
				continue
			}
			for _, pattern := range []string{"esp_*.h", "driver/*.h", "nvs*.h"} {
				files, _ := filepath.Glob(filepath.Join(dir, pattern))
				for _, file := range files {
					header, _ := filepath.Rel(dir, file)
					if strings.ContainsAny(header, "\"\\\r\n") {
						continue
					}
					data, err := os.ReadFile(file)
					if err != nil {
						continue
					}
					code := cTokens.ReplaceAll(data, nil)
					for _, m := range prototype.FindAllSubmatch(code, -1) {
						fn := string(m[1])
						if !apiName.MatchString(fn) {
							continue
						}
						h := apiHeader{header, name}
						if prev, ok := index[fn]; ok && prev != h {
							h = apiHeader{}
						}
						index[fn] = h
					}
				}
			}
		}
	}
	return index
}

type position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// LSP positions use UTF-16 code units. Stay on character boundaries even
// when a comment contains an astral character.
func (pos position) offset(text string) int {
	if pos.Line < 0 || pos.Character < 0 {
		return -1
	}
	start := 0
	for i := 0; i < pos.Line; i++ {
		n := strings.IndexByte(text[start:], '\n')
		if n < 0 {
			return -1
		}
		start += n + 1
	}
	col := 0
	for i, r := range text[start:] {
		if col == pos.Character {
			return start + i
		}
		if r == '\n' || col > pos.Character {
			return -1
		}
		col++
		if r > 0xffff {
			col++
		}
	}
	if col == pos.Character {
		return len(text)
	}
	return -1
}

func (h apiHeader) edit(inc includes, text string) map[string]any {
	before := text[:inc.offset]
	pos := position{Line: strings.Count(before, "\n")}
	if pos.Line == 0 && inc.offset > 0 {
		pos.Character = 1
	} // UTF-8 BOM
	return map[string]any{
		"range":   map[string]position{"start": pos, "end": pos},
		"newText": "#include \"" + h.name + "\"" + inc.eol,
	}
}

func addIncludeEdits(raw []byte, text string, catalog map[string]apiHeader) []byte {
	var msg map[string]any
	if json.Unmarshal(raw, &msg) != nil {
		return raw
	}
	result, _ := msg["result"].(map[string]any)
	items, _ := result["items"].([]any)
	if len(items) == 0 {
		return raw
	}
	inc := scanIncludes(text)
	changed := false
	for _, entry := range items {
		item, _ := entry.(map[string]any)
		fn, _ := item["filterText"].(string)
		h := catalog[fn]
		if h.name == "" || item["kind"] != float64(3) || item["additionalTextEdits"] != nil {
			continue
		}
		if _, ok := inc.seen[h.name]; ok {
			continue
		}
		item["additionalTextEdits"] = []any{h.edit(inc, text)}
		note := "ESP-IDF: " + h.name + " (" + h.component + "). Missing header? Save and run ESP-IDF: Fix Dependencies."
		switch doc := item["documentation"].(type) {
		case map[string]any:
			value, _ := doc["value"].(string)
			doc["value"] = note + "\n\n" + value
		case string:
			item["documentation"] = note + "\n\n" + doc
		case nil:
			item["documentation"] = note
		}
		changed = true
	}
	if changed {
		if updated, err := json.Marshal(msg); err == nil {
			return updated
		}
	}
	return raw
}
