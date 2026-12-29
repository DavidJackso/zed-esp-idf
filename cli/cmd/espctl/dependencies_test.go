package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRequirements(t *testing.T) {
	for _, test := range []struct{ before, after string }{
		{`idf_component_register(SRCS "test.c")`, `idf_component_register(SRCS "test.c" PRIV_REQUIRES esp_wifi)`},
		{"idf_component_register(\r\n    SRCS test.c\r\n)\r\n", "idf_component_register(\r\n    SRCS test.c\r\n    PRIV_REQUIRES esp_wifi\r\n)\r\n"},
		{"# idf_component_register()\nidf_component_register(SRCS \"a(b).c\" # )\n PRIV_REQUIRES gpio)", "# idf_component_register()\nidf_component_register(SRCS \"a(b).c\" # )\n PRIV_REQUIRES esp_wifi gpio)"},
	} {
		got, err := addRequirements(test.before, []string{"esp_wifi"})
		if err != nil || got != test.after {
			t.Errorf("%q, %v", got, err)
		}
	}
	for _, src := range []string{"", "idf_component_register(SRCS x.c", "idf_component_register(\nPRIV_REQUIRES ${libs})", "idf_component_register(REQUIRES esp_wifi)", "idf_component_register()\nidf_component_register()", "#[[\nidf_component_register()\n]]"} {
		if _, err := addRequirements(src, []string{"esp_wifi"}); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
	if _, err := addRequirements("idf_component_register()", []string{"bad)"}); err == nil {
		t.Error("accepted invalid component")
	}
}

func TestReconfigureRollback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "CMakeLists.txt")
	const before = "idf_component_register(SRCS test.c)\n"
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0640); err != nil {
			t.Fatal(err)
		}
	}
	failure := errors.New("test error")
	for _, concurrent := range []bool{false, true} {
		write(before)
		want := before
		err := fixRequirements(path, []string{"esp_wifi"}, func() error {
			data, err := os.ReadFile(path)
			if err != nil || !strings.Contains(string(data), "PRIV_REQUIRES esp_wifi") {
				t.Fatalf("missing edit: %q, %v", data, err)
			}
			if concurrent {
				want = "# user edit\n" + string(data)
				write(want)
			}
			return failure
		})
		if !errors.Is(err, failure) {
			t.Fatalf("expected failure, got %v", err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != want {
			t.Fatalf("unexpected contents: %q, %v", data, err)
		}
	}
}

func TestDependencyDetection(t *testing.T) {
	root := t.TempDir()
	project := project{Components: map[string]component{}}
	add := func(name, header string) string {
		dir := filepath.Join(root, name, "public headers")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, header), nil, 0644); err != nil {
			t.Fatal(err)
		}
		project.Components[name] = component{Dir: filepath.Dir(dir), Includes: []string{"public headers"}}
		return dir
	}
	visible := add("transitive", "visible.h")
	add("esp_wifi", "esp_wifi.h")
	add("optional", "maybe.h")
	file := filepath.Join(root, "test.c")
	if err := os.WriteFile(file, []byte(`/* #include "ignored.h" */
#include "esp_wifi.h"
#include <esp_wifi.h>
#include "visible.h"
#if CONFIG_EXAMPLE
#include "maybe.h"
#endif
`), 0644); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []compileCommand{
		{Command: `cc -I"` + visible + `" -c test.c`},
		{Arguments: []string{"cc", "-isystem", visible}},
	} {
		got, err := project.dependencies(file, component{}, cmd.includeDirs(), io.Discard)
		if err != nil || !slices.Equal(got, []string{"esp_wifi"}) {
			t.Errorf("dependencies %v, %v", got, err)
		}
	}
	add("other", "esp_wifi.h")
	if _, err := project.dependencies(file, component{}, []string{visible}, io.Discard); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("duplicate provider: %v", err)
	}
}

func TestCheckArguments(t *testing.T) {
	for _, args := range [][]string{{"--fix"}, {"--force"}, {"one", "two"}} {
		if code := runCheck(args, io.Discard, io.Discard); code != 2 {
			t.Fatalf("accepted %v", args)
		}
	}
}
