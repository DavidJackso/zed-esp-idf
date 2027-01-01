package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// Include open comments and unfinished literals in a buffer being edited.
var nonCode = regexp.MustCompile(`(?s)/\*.*?(?:\*/|\z)|//[^\n]*|"(?:\\.|[^"\\\n])*(?:"|\n|\z)|'(?:\\.|[^'\\\n])*(?:'|\n|\z)`)
var configWord = regexp.MustCompile(`\bCONFIG_[A-Za-z0-9_]*$`)
var configDirective = regexp.MustCompile(`^#[ \t]*(?:if|ifdef|ifndef|elif|elifdef|elifndef)\b`)

func (r completionRequest) configPrefix() string {
	if !strings.Contains(r.text, "CONFIG_") {
		return ""
	}
	end := r.cursor.offset(r.text)
	if end < 0 {
		return ""
	}
	line := r.text[strings.LastIndexByte(r.text[:end], '\n')+1 : end]
	prefix := configWord.FindString(line)
	if prefix == "" {
		return ""
	}
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "#") && !configDirective.MatchString(line) {
		return ""
	}
	for _, span := range nonCode.FindAllStringIndex(r.text[:end], -1) {
		if span[1] == end {
			return ""
		}
	}
	return prefix
}

func (opt configOption) describe(item map[string]any) {
	doc := opt.name
	if opt.value != "" {
		item["detail"] = opt.value
		doc += " = " + opt.value
	}
	doc += "\n" + configHeader
	if opt.menu != "" {
		doc += "\nmenuconfig → " + opt.menu
	}
	if opt.help != "" {
		doc += "\n\n" + opt.help
	}
	item["documentation"] = map[string]string{"kind": "plaintext", "value": doc}
}

// Keep clangd's ranking, text edits and unrelated symbols. Add entries missing
// from the index, including in preprocessor conditions.
func (r completionRequest) configCompletions(raw []byte, prefix string, options []configOption) []byte {
	if len(options) == 0 {
		return raw
	}
	var msg map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&msg) != nil || msg["error"] != nil {
		return raw
	}
	result, ok := msg["result"].(map[string]any)
	if !ok {
		// LSP also permits an array or null for a completion response.
		if _, present := msg["result"]; !present {
			return raw
		}
		items, isList := msg["result"].([]any)
		if !isList && msg["result"] != nil {
			return raw
		}
		result = map[string]any{"items": items, "isIncomplete": false}
		msg["result"] = result
	}
	items, _ := result["items"].([]any)
	existing := make(map[string]map[string]any, len(items))
	for _, entry := range items {
		item, _ := entry.(map[string]any)
		name, _ := item["filterText"].(string)
		if name == "" {
			name, _ = item["label"].(string)
		}
		existing[name] = item
	}
	start := r.cursor
	start.Character -= len(prefix)
	inc := scanIncludes(r.text)
	_, included := inc.seen["sdkconfig.h"]
	insert := (apiHeader{name: "sdkconfig.h"}).edit(inc, r.text)
	canInsert := !included && inc.offset < start.offset(r.text)
	changed := false
	for _, opt := range options {
		if !strings.HasPrefix(opt.name, prefix) {
			continue
		}
		item := existing[opt.name]
		if item == nil {
			if len(items) >= 300 {
				result["isIncomplete"] = true
				changed = true
				continue
			}
			item = map[string]any{
				"label": opt.name, "filterText": opt.name, "kind": 21,
				"textEdit": map[string]any{
					"range":   map[string]position{"start": start, "end": r.cursor},
					"newText": opt.name,
				},
			}
			items = append(items, item)
		}
		if canInsert && item["additionalTextEdits"] == nil {
			item["additionalTextEdits"] = []any{insert}
		}
		opt.describe(item)
		changed = true
	}
	if !changed {
		return raw
	}
	result["items"] = items
	updated, err := json.Marshal(msg)
	if err != nil {
		return raw
	}
	return updated
}
