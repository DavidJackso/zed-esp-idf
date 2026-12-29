package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Mask comments without changing byte offsets in the open document.
var cTokens = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'`)
var includeLine = regexp.MustCompile(`^[ \t]*#[ \t]*include[ \t]*[<"]([a-zA-Z0-9_./+-]+)[>"]`)
var condition = regexp.MustCompile(`^[ \t]*#[ \t]*(if|ifdef|ifndef|elif|else|endif)\b`)

type includes struct {
	seen   map[string]bool
	offset int
	eol    string
}

func scanIncludes(src string) includes {
	result := includes{seen: make(map[string]bool), eol: "\n"}
	if strings.Contains(src, "\r\n") {
		result.eol = "\r\n"
	}
	if strings.HasPrefix(src, "\ufeff") {
		result.offset = len("\ufeff")
	}
	text := cTokens.ReplaceAllStringFunc(src[result.offset:], func(s string) string {
		if s[0] != '/' {
			return s
		}
		// Treat an entire block comment as whitespace so a new directive
		// can never land inside a multi-line comment.
		return strings.Repeat(" ", len(s))
	})
	pos := result.offset
	depth := 0
	inPreamble := true
	for _, line := range strings.SplitAfter(text, "\n") {
		pos += len(line)
		if m := condition.FindStringSubmatch(line); m != nil {
			inPreamble = false
			switch m[1] {
			case "endif":
				if depth > 0 {
					depth--
				}
			case "if", "ifdef", "ifndef":
				depth++
			}
		} else if m := includeLine.FindStringSubmatch(line); m != nil {
			// A conditional include suppresses duplicate insertions. Only
			// unconditional includes are candidates for automatic CMake edits.
			result.seen[m[1]] = result.seen[m[1]] || depth == 0
		} else if strings.TrimSpace(line) != "" {
			inPreamble = false
		}
		if inPreamble && strings.HasSuffix(line, "\n") && (len(result.seen) == 0 || strings.TrimSpace(line) != "") {
			result.offset = pos
		}
	}
	return result
}

func (p *project) dependencies(file string, c component, dirs []string, out io.Writer) ([]string, error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	dirs = append(dirs, filepath.Dir(file))
	var missing []string
	var problems []error
	for header, unconditional := range scanIncludes(string(src)).seen {
		if !unconditional || !filepath.IsLocal(header) || slices.ContainsFunc(dirs, func(dir string) bool { return hasHeader(dir, header) }) {
			continue
		}
		providers := p.providers(header)
		switch len(providers) {
		case 0:
			// Ignore standard library and local headers outside IDF.
			if strings.HasPrefix(header, "esp_") || strings.HasPrefix(header, "driver/") {
				problems = append(problems, fmt.Errorf("%s: no public provider in the active build", header))
			}
		case 1:
			name := providers[0]
			if slices.Contains(c.Requires, name) || slices.Contains(c.Private, name) {
				problems = append(problems, fmt.Errorf("%s already requires %s. Run espctl reconfigure", file, name))
				continue
			}
			fmt.Fprintf(out, "Missing %s -> %s\n", header, name)
			missing = append(missing, name)
		default:
			problems = append(problems, fmt.Errorf("%s: ambiguous providers %v", header, providers))
		}
	}
	slices.Sort(missing)
	return slices.Compact(missing), errors.Join(problems...)
}

var componentName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*$`)
var registerCall = regexp.MustCompile(`(?im)^[ \t]*idf_component_register[ \t\r\n]*\(`)
var cmakeToken = regexp.MustCompile(`#[^\n]*|"(?:\\.|[^"\\])*"|[()]|[^\s()#"]+`)

// Only edit a single literal registration. Leave variable expansion, bracket
// arguments and nested calls to CMake rather than guessing their meaning.
func addRequirements(src string, names []string) (string, error) {
	for _, name := range names {
		if !componentName.MatchString(name) {
			return "", fmt.Errorf("invalid component name %q", name)
		}
	}
	unsupported := errors.New("cannot safely update this CMakeLists.txt. Add the dependencies manually and run espctl reconfigure")
	if strings.ContainsAny(src, "[]") {
		return "", unsupported
	}
	calls := registerCall.FindAllStringIndex(src, -1)
	if len(calls) != 1 {
		return "", unsupported
	}
	start := calls[0][1]
	insert, end := -1, -1
	for _, loc := range cmakeToken.FindAllStringIndex(src[start:], -1) {
		word := src[start+loc[0] : start+loc[1]]
		if word[0] == '#' {
			continue
		}
		if word == ")" {
			end = start + loc[0]
			break
		}
		if word == "(" || strings.ContainsAny(word, "$;\\") {
			return "", unsupported
		}
		if word == "PRIV_REQUIRES" {
			if insert >= 0 {
				return "", unsupported
			}
			insert = start + loc[1]
		}
		if slices.Contains(names, strings.Trim(word, `"`)) {
			return "", fmt.Errorf("%s already appears in the registration. Run espctl reconfigure", word)
		}
	}
	if end < 0 {
		return "", unsupported
	}
	add := " " + strings.Join(names, " ")
	if insert < 0 {
		insert = end
		add = " PRIV_REQUIRES" + add
		if strings.Contains(src[start:end], "\n") {
			eol := "\n"
			if strings.Contains(src, "\r\n") {
				eol = "\r\n"
			}
			line := strings.LastIndex(src[:end], "\n") + 1
			if strings.TrimSpace(src[line:end]) == "" {
				insert = line
				add = src[line:end] + "   " + add + eol
			} else {
				add = eol + strings.Repeat(" ", len("idf_component_register(")-1) + add
			}
		}
	}
	return src[:insert] + add + src[insert:], nil
}

func replaceUnchanged(path string, before, after []byte) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file: %s", path)
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".espctl-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(after)
	if err := errors.Join(writeErr, f.Chmod(info.Mode().Perm()), f.Close()); err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, before) {
		return fmt.Errorf("%s changed during the operation", path)
	}
	return os.Rename(f.Name(), path)
}
