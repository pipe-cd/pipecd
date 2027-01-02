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
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"golang.org/x/mod/module"
)

const (
	kindStage      = "stage"
	kindDeployment = "deployment"
)

//go:embed templates
var templateFS embed.FS

// layout says which templates make a plugin of one kind and where their files go.
type layout struct {
	templates *template.Template
	// files maps the templates rendered once per plugin to their files.
	files map[string]string
	// stageDir is the directory of the stage executors, rendered once per stage
	// from stage.go.tmpl.
	stageDir string
	// defaultStage is the suffix of the stage named after the plugin, used when
	// no stage is given.
	defaultStage string
}

var layouts = map[string]layout{
	kindStage: {
		templates: parseTemplates(kindStage),
		files: map[string]string{
			"go.mod.tmpl":         "go.mod",
			"main.go.tmpl":        "main.go",
			"plugin.go.tmpl":      "plugin.go",
			"plugin_test.go.tmpl": "plugin_test.go",
			"README.md.tmpl":      "README.md",
		},
		stageDir:     ".",
		defaultStage: "_RUN",
	},
	kindDeployment: {
		templates: parseTemplates(kindDeployment),
		files: map[string]string{
			"go.mod.tmpl":           "go.mod",
			"main.go.tmpl":          "main.go",
			"config.go.tmpl":        "config/config.go",
			"plugin.go.tmpl":        "deployment/plugin.go",
			"pipeline.go.tmpl":      "deployment/pipeline.go",
			"pipeline_test.go.tmpl": "deployment/pipeline_test.go",
			"README.md.tmpl":        "README.md",
		},
		stageDir:     "deployment",
		defaultStage: "_SYNC",
	},
}

// Both kinds use the same go.mod.tmpl, so they depend on the same versions.
func parseTemplates(kind string) *template.Template {
	return template.Must(template.ParseFS(templateFS, "templates/go.mod.tmpl", "templates/"+kind+"/*"))
}

// The templates put the names in Go strings and YAML without escaping them, so
// these must not allow quotes, spaces or line breaks.
var (
	pluginNameRegex = regexp.MustCompile(`^[a-z][a-z0-9]*(?:[-_][a-z0-9]+)*$`)
	stageNameRegex  = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*$`)
)

type plugin struct {
	Kind   string
	Name   string
	Module string
	Stages []stage
	// Rollback is the stage that rolls back a deployment. Only deployment
	// plugins have one.
	Rollback *stage
}

// stage is one stage of the generated plugin, for example MY_STAGE with
// stageMyStage, executeMyStage and my_stage_stage.go.
type stage struct {
	Name      string
	ConstName string
	Method    string
	File      string
}

// stageFile is the data of stage.go.tmpl.
type stageFile struct {
	stage
	Module     string
	IsRollback bool
}

func newPlugin(kind, name, modulePath string, stageNames []string) (*plugin, error) {
	l, ok := layouts[kind]
	if !ok {
		return nil, fmt.Errorf("invalid kind %q: use %q or %q", kind, kindStage, kindDeployment)
	}
	if !pluginNameRegex.MatchString(name) {
		return nil, fmt.Errorf("invalid plugin name %q: use lowercase letters and digits, optionally joined by '-' or '_', starting with a letter", name)
	}
	// CheckPath also rejects paths without a dot, which can clash with the
	// standard library.
	if err := module.CheckPath(modulePath); err != nil {
		return nil, err
	}

	prefix := strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
	if len(stageNames) == 0 {
		stageNames = []string{prefix + l.defaultStage}
	}

	p := &plugin{Kind: kind, Name: name, Module: modulePath}
	seen := make(map[string]string, len(stageNames)+1)
	if kind == kindDeployment {
		rollback := newStage(prefix + "_ROLLBACK")
		p.Rollback = &rollback
		seen[rollback.ConstName] = rollback.Name
	}

	for _, n := range stageNames {
		if !stageNameRegex.MatchString(n) {
			return nil, fmt.Errorf("invalid stage name %q: use UPPER_SNAKE_CASE such as MY_STAGE", n)
		}
		s := newStage(n)
		// A1 and A_1 both become stageA1.
		if other, ok := seen[s.ConstName]; ok {
			switch {
			case p.Rollback != nil && other == p.Rollback.Name:
				return nil, fmt.Errorf("stage %q clashes with the rollback stage %q, which is always generated", n, other)
			case other == n:
				return nil, fmt.Errorf("duplicate stage %q", n)
			default:
				return nil, fmt.Errorf("stages %q and %q would generate the same Go identifier", other, n)
			}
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

// generate returns the content of the generated files by their slash-separated
// path.
func (p *plugin) generate() (map[string][]byte, error) {
	l := layouts[p.Kind]
	stages := make([]stageFile, 0, len(p.Stages)+1)
	for _, s := range p.Stages {
		stages = append(stages, stageFile{stage: s, Module: p.Module})
	}
	if p.Rollback != nil {
		stages = append(stages, stageFile{stage: *p.Rollback, Module: p.Module, IsRollback: true})
	}

	files := make(map[string][]byte, len(l.files)+len(stages))
	for tmpl, file := range l.files {
		content, err := render(l.templates, tmpl, file, p)
		if err != nil {
			return nil, err
		}
		files[file] = content
	}
	for _, s := range stages {
		file := path.Join(l.stageDir, s.File)
		content, err := render(l.templates, "stage.go.tmpl", file, s)
		if err != nil {
			return nil, err
		}
		files[file] = content
	}
	return files, nil
}

func render(templates *template.Template, tmpl, file string, data any) ([]byte, error) {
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

	for name, content := range files {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return fmt.Errorf("failed to create the directory of %s: %w", name, err)
		}
		if err := os.WriteFile(file, content, 0o644); err != nil {
			return fmt.Errorf("failed to write %s: %w", name, err)
		}
	}
	return nil
}
