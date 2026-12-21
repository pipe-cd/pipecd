// Copyright 2026 The PipeCD Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package scaffold generates the source of a new piped plugin.
package scaffold

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"golang.org/x/mod/module"
)

//go:embed templates/stage/*
var templateFS embed.FS

var templates = template.Must(template.ParseFS(templateFS, "templates/stage/*"))

// pluginFiles are rendered once per plugin, each from <file>.tmpl. The stage
// executors are rendered once per stage from stage.go.tmpl.
var pluginFiles = []string{"go.mod", "main.go", "plugin.go", "plugin_test.go", "README.md"}

// The templates put the names in Go strings and YAML without escaping them, so
// these must not allow quotes, spaces or line breaks.
var (
	pluginNameRegex = regexp.MustCompile(`^[a-z][a-z0-9]*(?:[-_][a-z0-9]+)*$`)
	stageNameRegex  = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*$`)
)

type plugin struct {
	Name   string
	Module string
	Stages []stage
}

// stage is one stage of the generated plugin, for example MY_STAGE with
// stageMyStage, executeMyStage and my_stage_stage.go.
type stage struct {
	Name      string
	ConstName string
	Method    string
	File      string
}

func newPlugin(name, modulePath string, stageNames []string) (*plugin, error) {
	if !pluginNameRegex.MatchString(name) {
		return nil, fmt.Errorf("invalid plugin name %q: use lowercase letters and digits, optionally joined by '-' or '_', starting with a letter", name)
	}
	// CheckPath also rejects paths without a dot, which can clash with the
	// standard library.
	if err := module.CheckPath(modulePath); err != nil {
		return nil, err
	}
	if len(stageNames) == 0 {
		stageNames = []string{strings.ToUpper(strings.ReplaceAll(name, "-", "_")) + "_RUN"}
	}

	p := &plugin{Name: name, Module: modulePath}
	seen := make(map[string]string, len(stageNames))
	for _, n := range stageNames {
		if !stageNameRegex.MatchString(n) {
			return nil, fmt.Errorf("invalid stage name %q: use UPPER_SNAKE_CASE such as MY_STAGE", n)
		}
		s := newStage(n)
		// A1 and A_1 both become stageA1.
		if other, ok := seen[s.ConstName]; ok {
			if other == n {
				return nil, fmt.Errorf("duplicate stage %q", n)
			}
			return nil, fmt.Errorf("stages %q and %q would generate the same Go identifier", other, n)
		}
		seen[s.ConstName] = n
		p.Stages = append(p.Stages, s)
	}
	return p, nil
}

func newStage(name string) stage {
	lower := strings.ToLower(name)
	var pascal string
	for _, w := range strings.Split(lower, "_") {
		pascal += strings.ToUpper(w[:1]) + w[1:]
	}
	return stage{
		Name:      name,
		ConstName: "stage" + pascal,
		Method:    "execute" + pascal,
		// Without the suffix, RUN_TEST would become run_test.go and PLUGIN would
		// overwrite plugin.go.
		File: lower + "_stage.go",
	}
}

// generate returns the content of the generated files by file name.
func (p *plugin) generate() (map[string][]byte, error) {
	files := make(map[string][]byte, len(pluginFiles)+len(p.Stages))
	for _, f := range pluginFiles {
		content, err := render(f+".tmpl", f, p)
		if err != nil {
			return nil, err
		}
		files[f] = content
	}
	for _, s := range p.Stages {
		content, err := render("stage.go.tmpl", s.File, s)
		if err != nil {
			return nil, err
		}
		files[s.File] = content
	}
	return files, nil
}

func render(tmpl, file string, data any) ([]byte, error) {
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, tmpl, data); err != nil {
		return nil, fmt.Errorf("failed to render %s: %w", file, err)
	}
	if !strings.HasSuffix(file, ".go") {
		return buf.Bytes(), nil
	}
	content, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("failed to format %s: %w", file, err)
	}
	return content, nil
}

// write refuses a directory that already has files, so a scaffold never lands on
// top of existing work. A freshly cloned empty repository is fine.
func write(dir string, files map[string][]byte) error {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("failed to read the output directory: %w", err)
	}
	for _, e := range entries {
		if e.Name() != ".git" {
			return fmt.Errorf("directory %s is not empty", dir)
		}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create the output directory: %w", err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			return fmt.Errorf("failed to write %s: %w", name, err)
		}
	}
	return nil
}
