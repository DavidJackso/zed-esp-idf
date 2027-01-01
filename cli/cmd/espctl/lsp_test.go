package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestIncludeEdits(t *testing.T) {
	catalog := map[string]apiHeader{"esp_wifi_start": {"esp_wifi.h", "esp_wifi"}}
	raw := []byte(`{"jsonrpc":"2.0","id":9,"result":{"items":[{"kind":3,"filterText":"esp_wifi_start","documentation":{"value":"Brief"}}]}}`)
	input := "// Проект\r\n#include <stdio.h>\r\nvoid f(){esp_wifi_sta}\r\n"
	updated := addIncludeEdits(raw, input, catalog)
	for _, fragment := range []string{`"line":2`, `"newText":"#include \"esp_wifi.h\"\r\n"`, "Fix Dependencies", "Brief"} {
		if !bytes.Contains(updated, []byte(fragment)) {
			t.Errorf("missing %s in %s", fragment, updated)
		}
	}
	if !json.Valid(updated) || !bytes.Equal(updated, addIncludeEdits(updated, input, catalog)) {
		t.Fatalf("duplicate edit: %s", updated)
	}
	for _, existing := range []string{`#include <esp_wifi.h>`, `# include "esp_wifi.h"`, "#ifdef X\n#include <esp_wifi.h>\n#endif"} {
		if !bytes.Equal(raw, addIncludeEdits(raw, existing, catalog)) {
			t.Fatalf("ignored existing %q", existing)
		}
	}
	if got := scanIncludes("/*\n#include <esp_wifi.h>\n*/\nvoid f() {}\n"); len(got.seen) != 0 || got.offset != len("/*\n#include <esp_wifi.h>\n*/\n") {
		t.Fatal(got)
	}
}

func TestIncrementalLSP(t *testing.T) {
	state := editorState{documents: map[string]string{}, pending: map[string]completionRequest{}}
	send := func(s string) {
		t.Helper()
		if !json.Valid([]byte(s)) {
			t.Fatal(s)
		}
		state.request([]byte(s))
	}
	send(`{"method":"textDocument/didOpen","params":{"textDocument":{"uri":"file:///x.cpp","text":"// 🐈\nvoid f(){}"}}}`)
	send(`{"method":"textDocument/didChange","params":{"textDocument":{"uri":"file:///x.cpp"},"contentChanges":[{"range":{"start":{"line":0,"character":5},"end":{"line":0,"character":5}},"text":"! "}]}}`)
	send(`{"id":"a","method":"textDocument/completion","params":{"textDocument":{"uri":"file:///x.cpp"}}}`)
	if got := state.pending[`"a"`].text; got != "// 🐈! \nvoid f(){}" {
		t.Fatalf("UTF-16 document: %q", got)
	}
	send(`{"method":"textDocument/didChange","params":{"textDocument":{"uri":"file:///x.cpp"},"contentChanges":[{"text":"new"}]}}`)
	if state.documents["file:///x.cpp"] != "new" {
		t.Fatal("missed full update")
	}
	raw := []byte(`{"id":"a","error":{"code":-32800}}`)
	if !bytes.Equal(raw, state.response(raw, nil)) || len(state.pending) != 0 {
		t.Fatal("cancelled request was not forwarded")
	}
	send(`{"method":"textDocument/didClose","params":{"textDocument":{"uri":"file:///x.cpp"}}}`)
	if len(state.documents) > 0 {
		t.Fatal("retained closed document")
	}
}

func TestLSPFraming(t *testing.T) {
	var out bytes.Buffer
	frames := "Content-Length: 2\r\n\r\n{}Content-Length: 2\r\n\r\n[]"
	grow := func(body []byte) []byte { return append(body, ' ') }
	if err := relayLSP(strings.NewReader(frames), &out, grow); err != nil || out.String() != "Content-Length: 3\r\n\r\n{} Content-Length: 3\r\n\r\n[] " {
		t.Fatalf("relay: %q %v", out.String(), err)
	}
	if relayLSP(strings.NewReader("Content-Length: -1\r\n\r\n"), io.Discard, grow) == nil {
		t.Fatal("accepted negative length")
	}
}
