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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"testing"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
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

type stubFetcher struct {
	contents map[string][]byte
}

func (s stubFetcher) Fetch(_ context.Context, target ocispec.Descriptor) (io.ReadCloser, error) {
	data, ok := s.contents[target.Digest.String()]
	if !ok {
		return nil, fmt.Errorf("not found: %s", target.Digest)
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s stubFetcher) Exists(_ context.Context, target ocispec.Descriptor) (bool, error) {
	_, ok := s.contents[target.Digest.String()]
	return ok, nil
}

func TestCopyOCIArtifact_IndexManifestWithoutPlatform(t *testing.T) {
	t.Parallel()

	const (
		indexDigest    = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
		noPlatDigest   = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
		linuxDigest    = "sha256:3333333333333333333333333333333333333333333333333333333333333333"
		layerDigest    = "sha256:4444444444444444444444444444444444444444444444444444444444444444"
		manifestDigest = linuxDigest
	)

	manifest := ocispec.Manifest{
		Layers: []ocispec.Descriptor{
			{MediaType: "text/plain", Digest: layerDigest, Size: 5},
		},
	}
	manifestData, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}

	testcases := []struct {
		name      string
		manifests []ocispec.Descriptor
		want      string
		wantErr   bool
	}{
		{
			name: "only manifest has no platform",
			manifests: []ocispec.Descriptor{
				{MediaType: ocispec.MediaTypeImageManifest, Digest: noPlatDigest, Size: 1},
			},
			wantErr: true,
		},
		{
			name: "manifest without platform is skipped for matching one",
			manifests: []ocispec.Descriptor{
				{MediaType: ocispec.MediaTypeImageManifest, Digest: noPlatDigest, Size: 1},
				{
					MediaType: ocispec.MediaTypeImageManifest,
					Digest:    manifestDigest,
					Size:      int64(len(manifestData)),
					Platform:  &ocispec.Platform{OS: "linux", Architecture: "amd64"},
				},
			},
			want: "hello",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			indexData, err := json.Marshal(ocispec.Index{Manifests: tc.manifests})
			if err != nil {
				t.Fatal(err)
			}
			fetcher := stubFetcher{contents: map[string][]byte{
				indexDigest:    indexData,
				manifestDigest: manifestData,
				layerDigest:    []byte("hello"),
			}}

			var dst bytes.Buffer
			err = copyOCIArtifact(t.Context(), &dst,
				ocispec.Descriptor{MediaType: ocispec.MediaTypeImageIndex, Digest: indexDigest},
				fetcher, "linux", "amd64", "", "")
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (dst=%q)", dst.String())
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if dst.String() != tc.want {
				t.Fatalf("got %q, want %q", dst.String(), tc.want)
			}
		})
	}
}
