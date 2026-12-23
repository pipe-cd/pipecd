// Copyright 2024 The PipeCD Authors.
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

package application

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/apiservice"
	"github.com/pipe-cd/pipecd/pkg/cli"
	"github.com/pipe-cd/pipecd/pkg/model"
)

type list struct {
	root *command

	appName  string
	appKind  string
	pipedID  string
	disabled bool
	cursor   string
	labels   []string
	limit    int32
	stdout   io.Writer
}

func newListCommand(root *command) *cobra.Command {
	c := &list{
		root:   root,
		stdout: os.Stdout,
	}
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Show the list of applications.",
		RunE:  cli.WithContext(c.run),
	}

	cmd.Flags().StringVar(&c.appName, "app-name", c.appName, "The application name.")
	cmd.Flags().StringVar(&c.appKind, "app-kind", c.appKind, fmt.Sprintf("The kind of application. (%s)", strings.Join(model.ApplicationKindStrings(), "|")))
	cmd.Flags().StringVar(&c.pipedID, "piped-id", c.pipedID, "The piped id.")
	cmd.Flags().BoolVar(&c.disabled, "disabled", c.disabled, "True to show only disabled applications.")
	cmd.Flags().StringVar(&c.cursor, "cursor", c.cursor, "The cursor which returned by the previous request applications list.")
	cmd.Flags().Int32Var(&c.limit, "limit", 10, "Upper limit on the number of return values. Default value is 10.")
	cmd.Flags().StringSliceVar(&c.labels, "label", c.labels, "The application label. Expect input in the form KEY:VALUE.")

	return cmd
}

func (c *list) run(ctx context.Context, _ cli.Input) error {
	if c.appKind != "" {
		if _, ok := model.ApplicationKind_value[c.appKind]; !ok {
			return fmt.Errorf("invalid application kind")
		}
	}

	labels, err := parseApplicationLabelFilters(c.labels)
	if err != nil {
		return err
	}

	cli, err := c.root.clientOptions.NewClient(ctx)
	if err != nil {
		return fmt.Errorf("failed to initialize client: %w", err)
	}
	defer cli.Close()

	req := &apiservice.ListApplicationsRequest{
		Name:     c.appName,
		Kind:     c.appKind,
		PipedId:  c.pipedID,
		Disabled: c.disabled,
		Cursor:   c.cursor,
		Limit:    c.limit,
		Labels:   labels,
	}

	resp, err := cli.ListApplications(ctx, req)
	if err != nil {
		return fmt.Errorf("failed to list application: %w", err)
	}

	bytes, err := json.Marshal(resp)
	if err != nil {
		return fmt.Errorf("failed to marshal applications: %w", err)
	}

	fmt.Fprintln(c.stdout, string(bytes))
	return nil
}

// parseApplicationLabelFilters parses KEY:VALUE label filters.
// A value may contain ":". Keys and values are trimmed. An entry that is
// not KEY:VALUE is an error so malformed filters are not silently ignored.
func parseApplicationLabelFilters(raw []string) (map[string]string, error) {
	labels := make(map[string]string, len(raw))
	for _, label := range raw {
		label = strings.TrimSpace(label)
		key, value, ok := strings.Cut(label, ":")
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if !ok || key == "" {
			return nil, fmt.Errorf("invalid label %q, must be KEY:VALUE", label)
		}
		labels[key] = value
	}
	return labels, nil
}
