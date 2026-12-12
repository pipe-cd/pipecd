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

package deploysource

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pipe-cd/pipecd/pkg/model"
)

type fakeSourceCloner struct {
	files map[string]string
}

func (c *fakeSourceCloner) Clone(_ context.Context, dest string) error {
	if err := os.MkdirAll(dest, 0700); err != nil {
		return err
	}
	for name, content := range c.files {
		path := filepath.Join(dest, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			return err
		}
	}
	return nil
}

func (c *fakeSourceCloner) Revision() string     { return "revision" }
func (c *fakeSourceCloner) RevisionName() string { return "target" }

func TestProviderGet(t *testing.T) {
	t.Parallel()

	const appConfig = `apiVersion: pipecd.dev/v1beta1
kind: Application
spec:
  name: app
`

	testcases := []struct {
		name        string
		files       map[string]string
		expectedErr string
	}{
		{
			name: "application config file exists",
			files: map[string]string{
				"app/app.pipecd.yaml": appConfig,
			},
		},
		{
			name:        "application config file is missing",
			files:       map[string]string{},
			expectedErr: "application config file app/app.pipecd.yaml was not found",
		},
		{
			name: "application config file is invalid",
			files: map[string]string{
				"app/app.pipecd.yaml": "kind: [",
			},
			expectedErr: "yaml:",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p := NewProvider(
				t.TempDir(),
				&fakeSourceCloner{files: tc.files},
				&model.ApplicationGitPath{Path: "app", ConfigFilename: "app.pipecd.yaml"},
				nil,
			)

			ds, err := p.Get(context.Background(), io.Discard)
			if tc.expectedErr != "" {
				require.ErrorContains(t, err, tc.expectedErr)
				assert.Nil(t, ds)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, "revision", ds.Revision)
			assert.Equal(t, "app.pipecd.yaml", ds.ApplicationConfigFilename)
			assert.Equal(t, []byte(appConfig), ds.ApplicationConfig)
			assert.Equal(t, filepath.Join(ds.RepoDir, "app"), ds.AppDir)
			assert.FileExists(t, filepath.Join(ds.AppDir, "app.pipecd.yaml"))
		})
	}
}
