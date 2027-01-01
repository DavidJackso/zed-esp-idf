package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

const (
	configHeader = "build/config/sdkconfig.h"
	configMenus  = "build/config/kconfig_menus.json"
)

type configOption struct {
	name, value, menu, help string
}

type configCache struct {
	header, menus os.FileInfo
	options       []configOption
}

func sameFileVersion(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == b
	}
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// Read only generated definitions. The menu tree also contains disabled
// options, so it can describe a macro but must never introduce one.
func (c *configCache) load() []configOption {
	header, err := os.Stat(configHeader)
	if err != nil || !header.Mode().IsRegular() {
		*c = configCache{}
		return nil
	}
	menus, _ := os.Stat(configMenus)
	if sameFileVersion(c.header, header) && sameFileVersion(c.menus, menus) {
		return c.options
	}
	data, err := os.ReadFile(configHeader)
	if err != nil {
		return nil
	}
	options := readConfigOptions(data)
	if menus != nil && menus.Mode().IsRegular() {
		if data, err := os.ReadFile(configMenus); err == nil {
			describeOptions(options, data)
		}
	}
	*c = configCache{header: header, menus: menus, options: options}
	return options
}

var configDefine = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*define[ \t]+(CONFIG_[A-Za-z0-9_]+)[ \t]+([^\r\n]+)`)
var configLiteral = regexp.MustCompile(`^(?:-?[0-9]+|0[xX][a-fA-F0-9]+|CONFIG_[A-Za-z0-9_]+)$`)

func readConfigOptions(data []byte) []configOption {
	var options []configOption
	seen := map[string]bool{}
	for _, m := range configDefine.FindAllSubmatch(data, -1) {
		name := string(m[1])
		if seen[name] {
			continue
		}
		seen[name] = true
		// Project-specific string options can hold credentials. Never copy
		// quoted or unrecognized values into the completion list.
		value := string(bytes.TrimSpace(m[2]))
		if !configLiteral.MatchString(value) {
			value = ""
		}
		options = append(options, configOption{name: name, value: value})
	}
	slices.SortFunc(options, func(a, b configOption) int { return strings.Compare(a.name, b.name) })
	return options
}

type menuNode struct {
	Name, Title, Help string
	Range             []json.RawMessage
	Children          []menuNode
}

func describeOptions(options []configOption, data []byte) {
	var nodes []menuNode
	if json.Unmarshal(data, &nodes) != nil {
		return
	}
	byName := make(map[string]*configOption, len(options))
	for i := range options {
		byName[strings.TrimPrefix(options[i].name, "CONFIG_")] = &options[i]
	}
	var walk func([]menuNode, []string)
	walk = func(nodes []menuNode, path []string) {
		for _, node := range nodes {
			next := path
			if node.Title != "" {
				next = append(path, node.Title)
			}
			if opt := byName[node.Name]; opt != nil && (node.Title != "" || node.Help != "") {
				opt.menu = strings.Join(next, " → ")
				opt.help = strings.TrimSpace(node.Help)
				if len(node.Range) == 2 && configLiteral.Match(node.Range[0]) && configLiteral.Match(node.Range[1]) {
					opt.help = strings.TrimSpace(fmt.Sprintf("Range %s … %s\n\n%s", node.Range[0], node.Range[1], opt.help))
				}
			}
			walk(node.Children, next)
		}
	}
	walk(nodes, nil)
}
