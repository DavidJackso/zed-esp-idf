package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type component struct {
	Dir      string
	Sources  []string
	Includes []string `json:"include_dirs"`
	Requires []string `json:"reqs"`
	Private  []string `json:"priv_reqs"`
}

type project struct {
	Root       string `json:"project_path"`
	SDK        string `json:"idf_path"`
	Target     string
	Components map[string]component `json:"build_component_info"`
}

func readProject() (*project, error) {
	data, err := os.ReadFile("build/project_description.json")
	if err != nil {
		return nil, err
	}
	var p project
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("invalid project_description.json: %w", err)
	}
	root, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	if filepath.Clean(p.Root) != root || !filepath.IsAbs(p.SDK) || len(p.Components) == 0 {
		return nil, errors.New("incomplete or stale build/project_description.json")
	}
	return &p, nil
}

func absolute(dir, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(dir, path)
}

func (p *project) source(path string) (string, component, error) {
	var owner string
	for name, c := range p.Components {
		for _, src := range c.Sources {
			if absolute(c.Dir, src) == path {
				if owner != "" && name != owner {
					return "", component{}, fmt.Errorf("multiple components compile %s", path)
				}
				owner = name
				break
			}
		}
	}
	if owner != "" {
		return owner, p.Components[owner], nil
	}
	return "", component{}, fmt.Errorf("%s is outside the build. Check SRCS in the component CMakeLists.txt and run espctl reconfigure", path)
}

// Check the actual include search paths, including transitive dependencies and
// projects whose main component implicitly requires all components.
type compileCommand struct {
	File, Directory, Command string
	Arguments                []string
}

var commandWord = regexp.MustCompile(`(?:[^\s"']+|"[^"]*"|'[^']*')+`)

func (c compileCommand) includeDirs() []string {
	args := c.Arguments
	if len(args) == 0 {
		args = commandWord.FindAllString(c.Command, -1)
	}
	var dirs []string
	for i := 0; i < len(args); i++ {
		arg := strings.Trim(args[i], `"'`)
		for _, flag := range []string{"-I", "-isystem", "-iquote", "-idirafter"} {
			path, ok := strings.CutPrefix(arg, flag)
			if !ok {
				continue
			}
			if path == "" && i+1 < len(args) {
				i++
				path = args[i]
			}
			if path = strings.Trim(path, `"'`); path != "" {
				dirs = append(dirs, absolute(c.Directory, path))
			}
			break
		}
	}
	return dirs
}

func readDatabase(file string) (int, []string, error) {
	f, err := os.Open("build/compile_commands.json")
	if err != nil {
		return 0, nil, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return 0, nil, errors.New("invalid compilation database")
	}
	var dirs []string
	n := 0
	found := file == ""
	for dec.More() {
		var c compileCommand
		if err := dec.Decode(&c); err != nil {
			return 0, nil, err
		}
		n++
		if c.File == "" || (c.Command == "" && len(c.Arguments) == 0) {
			return 0, nil, fmt.Errorf("invalid compilation command %d", n)
		}
		if file != "" && absolute(c.Directory, c.File) == file {
			if found {
				return n, nil, fmt.Errorf("multiple compile commands for %s", file)
			}
			found = true
			dirs = c.includeDirs()
		}
	}
	if _, err := dec.Token(); err != nil || n == 0 {
		return 0, nil, errors.New("empty or incomplete compilation database")
	}
	if !found {
		return n, nil, fmt.Errorf("missing compile command for %s", file)
	}
	return n, dirs, nil
}

func hasHeader(dir, header string) bool {
	info, err := os.Stat(filepath.Join(dir, header))
	return err == nil && info.Mode().IsRegular()
}

func (p *project) providers(header string) []string {
	var providers []string
	if !filepath.IsLocal(header) {
		return nil
	}
	for name, c := range p.Components {
		for _, dir := range c.Includes {
			if hasHeader(absolute(c.Dir, dir), header) {
				providers = append(providers, name)
				break
			}
		}
	}
	slices.Sort(providers)
	return providers
}
