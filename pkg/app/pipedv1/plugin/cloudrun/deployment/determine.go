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
	"errors"
	"fmt"
	"os"
	"strings"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"sigs.k8s.io/yaml"
)

// serviceManifest holds the fields of a Cloud Run service manifest that are needed to determine versions.
type serviceManifest struct {
	Spec struct {
		Template struct {
			Spec struct {
				Containers []struct {
					Image string `json:"image"`
				} `json:"containers"`
			} `json:"spec"`
		} `json:"template"`
	} `json:"spec"`
}

// loadContainerImages returns the images of all containers in the service manifest,
// in the order they are defined and without duplicates.
func loadContainerImages(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read service manifest: %w", err)
	}

	var manifest serviceManifest
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("failed to parse service manifest: %w", err)
	}

	containers := manifest.Spec.Template.Spec.Containers
	images := make([]string, 0, len(containers))
	seen := make(map[string]struct{}, len(containers))
	for _, c := range containers {
		if c.Image == "" {
			continue
		}
		if _, ok := seen[c.Image]; ok {
			continue
		}
		seen[c.Image] = struct{}{}
		images = append(images, c.Image)
	}

	if len(images) == 0 {
		return nil, errors.New("no container image was found in spec.template.spec.containers")
	}
	return images, nil
}

type containerImage struct {
	name   string
	tag    string
	digest string
}

// parseContainerImage splits an image reference into its name, tag and digest.
func parseContainerImage(image string) (img containerImage) {
	ref := image

	if idx := strings.Index(ref, "@"); idx != -1 {
		img.digest = ref[idx+1:]
		ref = ref[:idx]
	}

	parts := strings.Split(ref, "/")
	last := parts[len(parts)-1]

	// Extract tag from the last segment, so that a registry port is not taken as the tag.
	if idx := strings.LastIndex(last, ":"); idx != -1 {
		img.tag = last[idx+1:]
		last = last[:idx]
	}

	img.name = last
	return
}

// version returns the digest, or the tag when the image has no digest.
// The digest is preferred because it decides which image is actually deployed.
func (img containerImage) version() string {
	if img.digest != "" {
		return img.digest
	}
	return img.tag
}

// determineVersions converts container images into artifact versions.
func determineVersions(images []string) []sdk.ArtifactVersion {
	versions := make([]sdk.ArtifactVersion, 0, len(images))
	for _, i := range images {
		image := parseContainerImage(i)
		versions = append(versions, sdk.ArtifactVersion{
			Version: image.version(),
			Name:    image.name,
			URL:     i,
		})
	}
	return versions
}
