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

package deployment

import (
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/cloudrunservice/config"
)

func writeManifest(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	return dir
}

func TestLoadContainerImages(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name     string
		manifest string
		want     []string
		wantErr  bool
	}{
		{
			name: "single container",
			manifest: `
apiVersion: serving.knative.dev/v1
kind: Service
metadata:
  name: helloworld
spec:
  template:
    spec:
      containers:
      - image: gcr.io/pipecd/helloworld:v0.1.0
`,
			want: []string{"gcr.io/pipecd/helloworld:v0.1.0"},
		},
		{
			name: "multiple containers keep their order and drop duplicates",
			manifest: `
spec:
  template:
    spec:
      containers:
      - image: gcr.io/pipecd/web:v1
      - image: gcr.io/pipecd/sidecar:v2
      - image: gcr.io/pipecd/web:v1
`,
			want: []string{"gcr.io/pipecd/web:v1", "gcr.io/pipecd/sidecar:v2"},
		},
		{
			name: "no containers",
			manifest: `
spec:
  template:
    spec:
      timeoutSeconds: 300
`,
			wantErr: true,
		},
		{
			name: "image missing",
			manifest: `
spec:
  template:
    spec:
      containers:
      - args:
        - server
`,
			wantErr: true,
		},
		{
			name:     "invalid YAML",
			manifest: "spec: [",
			wantErr:  true,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := writeManifest(t, "service.yaml", tc.manifest)

			got, err := loadContainerImages(filepath.Join(dir, "service.yaml"))
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestDetermineVersions(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name  string
		image string
		want  sdk.ArtifactVersion
	}{
		{
			name:  "tag",
			image: "gcr.io/pipecd/web:v1",
			want:  sdk.ArtifactVersion{Name: "web", Version: "v1", URL: "gcr.io/pipecd/web:v1"},
		},
		{
			name:  "digest",
			image: "gcr.io/pipecd/web@sha256:abc",
			want:  sdk.ArtifactVersion{Name: "web", Version: "sha256:abc", URL: "gcr.io/pipecd/web@sha256:abc"},
		},
		{
			name:  "tag and digest",
			image: "gcr.io/pipecd/web:v1@sha256:abc",
			want:  sdk.ArtifactVersion{Name: "web", Version: "sha256:abc", URL: "gcr.io/pipecd/web:v1@sha256:abc"},
		},
		{
			name:  "registry port and tag",
			image: "localhost:5000/web:v1",
			want:  sdk.ArtifactVersion{Name: "web", Version: "v1", URL: "localhost:5000/web:v1"},
		},
		{
			name:  "no tag",
			image: "localhost:5000/web",
			want:  sdk.ArtifactVersion{Name: "web", Version: "", URL: "localhost:5000/web"},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, []sdk.ArtifactVersion{tc.want}, determineVersions([]string{tc.image}))
		})
	}
}

func TestPlugin_DetermineVersions(t *testing.T) {
	t.Parallel()

	manifest := `
spec:
  template:
    spec:
      containers:
      - image: gcr.io/pipecd/web:v1
`

	testcases := []struct {
		name         string
		manifestFile string
		want         *sdk.DetermineVersionsResponse
		wantErr      bool
	}{
		{
			name:         "configured manifest file",
			manifestFile: "custom.yaml",
			want: &sdk.DetermineVersionsResponse{
				Versions: []sdk.ArtifactVersion{
					{Name: "web", Version: "v1", URL: "gcr.io/pipecd/web:v1"},
				},
			},
		},
		{
			name:         "manifest file not found",
			manifestFile: "missing.yaml",
			wantErr:      true,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			input := &sdk.DetermineVersionsInput[config.CloudRunApplicationSpec]{
				Request: sdk.DetermineVersionsRequest[config.CloudRunApplicationSpec]{
					DeploymentSource: sdk.DeploymentSource[config.CloudRunApplicationSpec]{
						ApplicationDirectory: writeManifest(t, "custom.yaml", manifest),
						ApplicationConfig: &sdk.ApplicationConfig[config.CloudRunApplicationSpec]{
							Spec: &config.CloudRunApplicationSpec{
								Input: config.CloudRunDeploymentInput{ServiceManifestFile: tc.manifestFile},
							},
						},
					},
				},
				Logger: zaptest.NewLogger(t),
			}

			got, err := (&Plugin{}).DetermineVersions(t.Context(), nil, input)
			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.want, got)
		})
	}
}
