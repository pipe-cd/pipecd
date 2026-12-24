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

package scaffold

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/pipe-cd/pipecd/pkg/cli"
)

type initCommand struct {
	kind      string
	name      string
	module    string
	stages    []string
	outputDir string
}

func NewCommand() *cobra.Command {
	i := &initCommand{
		kind: kindStage,
	}
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Generate a new plugin.",
		Long:  "Generate the source of a stage or deployment plugin that compiles and passes its own tests, with one stub for each stage.",
		Example: `  pipedev init --name my-plugin --module github.com/your-org/my-plugin
  pipedev init --name my-plugin --module github.com/your-org/my-plugin --stages MY_PREPARE,MY_CHECK
  pipedev init --kind deployment --name my-plugin --module github.com/your-org/my-plugin`,
		// Without this, "--stages A B" would drop B silently.
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("unexpected arguments %v (hint: separate --stages with commas, e.g. A,B)", args)
			}
			return nil
		},
		RunE: cli.WithContext(i.run),
	}

	cmd.Flags().StringVar(&i.kind, "kind", i.kind, "The kind of the plugin, 'stage' or 'deployment'. A deployment plugin also gets a rollback stage.")
	cmd.Flags().StringVar(&i.name, "name", i.name, "The name of the plugin, as it is registered in the piped config. For example, 'my-plugin'.")
	cmd.Flags().StringVar(&i.module, "module", i.module, "The Go module path of the plugin. For example, 'github.com/your-org/my-plugin'.")
	cmd.Flags().StringSliceVar(&i.stages, "stages", i.stages, "The stages of the plugin, in UPPER_SNAKE_CASE. For example, 'MY_PREPARE,MY_CHECK'. Defaults to one stage named after the plugin.")
	cmd.Flags().StringVar(&i.outputDir, "output-dir", i.outputDir, "The directory to generate the plugin in. It must not exist or must be empty, a .git directory is fine. Defaults to a directory named after the plugin.")

	cmd.MarkFlagRequired("name")
	cmd.MarkFlagRequired("module")

	return cmd
}

func (i *initCommand) run(ctx context.Context, input cli.Input) error {
	p, err := newPlugin(i.kind, i.name, i.module, i.stages)
	if err != nil {
		return err
	}
	files, err := p.generate()
	if err != nil {
		return err
	}

	dir := i.outputDir
	if dir == "" {
		dir = i.name
	}
	if err := write(dir, files); err != nil {
		return err
	}

	input.Logger.Info("successfully generated the plugin", zap.String("dir", dir), zap.Int("files", len(files)))

	return nil
}
