// Copyright 2025 The PipeCD Authors.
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

package oci

import (
	"fmt"
	"os"
	"testing"
)

func TestPullFileFromRegistry(t *testing.T) {
	if dockerSkipReason != "" {
		t.Skip(dockerSkipReason)
	}
	t.Parallel()

	// OCI_REGISTRY_HOST is set by TestMain in main_test.go
	ociURL := fmt.Sprintf("oci://%s/test-pull", os.Getenv("OCI_REGISTRY_HOST"))

	testcases := pushTestFiles(t, t.TempDir(), ociURL)

	for platform, content := range testcases {
		t.Run(fmt.Sprintf("platform=%s", platform), func(t *testing.T) {
			t.Parallel()

			workDir := t.TempDir()
			dst, err := os.CreateTemp(workDir, "test.txt")
			if err != nil {
				t.Fatalf("could not create temporary file: %s", err)
			}
			defer os.Remove(dst.Name())

			if err := PullFileFromRegistry(
				t.Context(),
				workDir,
				dst,
				ociURL,
				WithInsecure(),
				WithUsername("testuser"),
				WithPassword("testpassword"),
				WithTargetOS(platform.OS),
				WithTargetArch(platform.Arch),
				WithMediaType("text/plain"),
				WithArtifactType("application/vnd.pipecd.test+type"),
			); err != nil {
				t.Fatalf("could not pull file from OCI: %s", err)
			}
			got, err := os.ReadFile(dst.Name())
			if err != nil {
				t.Fatalf("could not read file: %s", err)
			}

			if string(got) != content {
				t.Fatalf("file content is not expected: %s", string(got))
			}
		})
	}
}

func TestParseOCIURL(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{"tag", "oci://example.com/repo:v1", false},
		{"no tag defaults latest", "oci://example.com/repo", false},
		{"digest", "oci://example.com/repo@sha256:abc", false},
		{"tag and digest", "oci://example.com/repo:v1@sha256:abc", false},
		{"host with port", "oci://localhost:5000/repo:v1", false},
		{"empty tag", "oci://example.com/repo:", true},
		{"empty digest", "oci://example.com/repo@", true},
		{"empty digest with tag", "oci://example.com/repo:v1@", true},
		{"empty repo with tag", "oci://example.com/:tag", true},
		{"empty repo no tag", "oci://example.com/", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := parseOCIURL(tc.url)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for %s", tc.url)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error for %s: %v", tc.url, err)
			}
		})
	}
}
