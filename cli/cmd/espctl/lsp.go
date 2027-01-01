package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
)

type change struct {
	Range *struct{ Start, End position }
	Text  string
}

type completionRequest struct {
	text   string
	cursor position
}

type editorState struct {
	mu        sync.Mutex
	documents map[string]string
	pending   map[string]completionRequest
	config    configCache
}

func (s *editorState) request(body []byte) {
	var req struct {
		ID     json.RawMessage
		Method string
		Params struct {
			TextDocument   struct{ URI, Text string }
			ContentChanges []change
			Position       position
		}
	}
	if json.Unmarshal(body, &req) != nil {
		return
	}
	doc := req.Params.TextDocument
	if doc.URI == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch req.Method {
	case "textDocument/didOpen":
		uri, err := url.Parse(doc.URI)
		if err == nil && uri.Scheme == "file" && isSource(uri.Path) {
			s.documents[doc.URI] = doc.Text
		}
	case "textDocument/didChange":
		text, ok := s.documents[doc.URI]
		if !ok {
			return
		}
		for _, c := range req.Params.ContentChanges {
			if c.Range == nil {
				text = c.Text
				continue
			}
			start, end := c.Range.Start.offset(text), c.Range.End.offset(text)
			if start < 0 || end < start {
				// Stop offering extra edits until the document is reopened.
				delete(s.documents, doc.URI)
				return
			}
			text = text[:start] + c.Text + text[end:]
		}
		s.documents[doc.URI] = text
	case "textDocument/didClose":
		delete(s.documents, doc.URI)
	case "textDocument/completion":
		if text, ok := s.documents[doc.URI]; ok && len(req.ID) > 0 {
			s.pending[string(req.ID)] = completionRequest{text, req.Params.Position}
		}
	}
}

func isSource(path string) bool {
	switch filepath.Ext(path) {
	case ".c", ".cc", ".cpp", ".cxx", ".C":
		return true
	}
	return false
}

func (s *editorState) response(body []byte, catalog map[string]apiHeader) []byte {
	var msg struct {
		ID     json.RawMessage
		Method string
	}
	if json.Unmarshal(body, &msg) != nil || len(msg.ID) == 0 || msg.Method != "" {
		return body
	}
	s.mu.Lock()
	req, ok := s.pending[string(msg.ID)]
	delete(s.pending, string(msg.ID))
	s.mu.Unlock()
	if !ok {
		return body
	}
	if prefix := req.configPrefix(); prefix != "" {
		return req.configCompletions(body, prefix, s.config.load())
	}
	return addIncludeEdits(body, req.text, catalog)
}

func relayLSP(in io.Reader, out io.Writer, transform func([]byte) []byte) error {
	r := bufio.NewReader(in)
	reader := textproto.NewReader(r)
	for {
		headers, err := reader.ReadMIMEHeader()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		length, err := strconv.Atoi(headers.Get("Content-Length"))
		if err != nil || length <= 0 || length > 128<<20 {
			return errors.New("invalid LSP message length")
		}
		body := make([]byte, length)
		if _, err := io.ReadFull(r, body); err != nil {
			return err
		}
		body = transform(body)
		if _, err := fmt.Fprintf(out, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
			return err
		}
		if _, err := out.Write(body); err != nil {
			return err
		}
	}
}

func runLSP(args []string, in io.Reader, out, errOut io.Writer) int {
	const usage = "Usage: espctl lsp --auto | /absolute/path/to/clangd [OPTIONS]"
	if helpRequested(args) {
		fmt.Fprintln(out, usage)
		return 0
	}
	var env *sdkEnvironment
	if len(args) == 1 && args[0] == "--auto" {
		if !checkProjectRoot("lsp --auto", errOut) {
			return 1
		}
		var err error
		env, err = loadEnvironment(errOut)
		if err != nil {
			fmt.Fprintln(errOut, "espctl lsp:", err)
			return 1
		}
		binary, flags, err := env.clangdCommand()
		if err != nil {
			fmt.Fprintln(errOut, "espctl lsp:", err)
			return 1
		}
		args = append([]string{binary, "--header-insertion=iwyu"}, flags...)
	}
	if len(args) == 0 || !filepath.IsAbs(args[0]) || filepath.Base(args[0]) != "clangd" {
		fmt.Fprintln(errOut, usage)
		return 2
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stderr = errOut
	p, err := readProject()
	var sdk sdkConfig
	var sdkErr error
	if env != nil {
		sdk = env.sdk
		cmd.Env = env.vars
	} else {
		home, _ := os.UserHomeDir()
		sdk, sdkErr = findSDK(home, runtime.GOOS)
	}
	// A missing build must not prevent ordinary clangd features from working.
	if err != nil || sdkErr != nil || filepath.Clean(p.SDK) != filepath.Clean(sdk.path) {
		if env != nil {
			fmt.Fprintln(errOut, "ESP-IDF build metadata missing or stale. Run espctl setup to enable SDK completions.")
		}
		cmd.Stdin, cmd.Stdout = in, out
		err = cmd.Run()
	} else {
		err = serveClangd(cmd, in, out, errOut, p.apiHeaders())
	}
	if err != nil {
		fmt.Fprintln(errOut, "espctl lsp:", err)
		return 1
	}
	return 0
}

func serveClangd(cmd *exec.Cmd, in io.Reader, out, errOut io.Writer, catalog map[string]apiHeader) error {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	state := editorState{documents: map[string]string{}, pending: map[string]completionRequest{}}
	go func() {
		defer stdin.Close()
		if err := relayLSP(in, stdin, func(b []byte) []byte { state.request(b); return b }); err != nil {
			fmt.Fprintln(errOut, "espctl lsp input:", err)
		}
	}()
	err = relayLSP(stdout, out, func(b []byte) []byte { return state.response(b, catalog) })
	if err != nil {
		_ = cmd.Process.Kill()
	}
	return errors.Join(err, cmd.Wait())
}
