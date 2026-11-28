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

package ecs

import (
	"fmt"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"sigs.k8s.io/yaml"

	"github.com/pipe-cd/pipecd/pkg/model"
)

func loadTaskDefinition(path string) (types.TaskDefinition, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return types.TaskDefinition{}, err
	}
	return parseTaskDefinition(data)
}

func parseTaskDefinition(data []byte) (types.TaskDefinition, error) {
	var obj types.TaskDefinition
	if err := yaml.Unmarshal(data, &obj); err != nil {
		return types.TaskDefinition{}, err
	}
	return obj, nil
}

// FindImageTag parses image tag from given ECS task definition.
// It returns the image digest instead when the image has one.
func FindImageTag(taskDefinition types.TaskDefinition) (string, error) {
	if len(taskDefinition.ContainerDefinitions) == 0 {
		return "", fmt.Errorf("container definition could not be empty")
	}
	name, tag, digest := parseContainerImage(*taskDefinition.ContainerDefinitions[0].Image)
	if name == "" {
		return "", fmt.Errorf("image name could not be empty")
	}
	return imageVersion(tag, digest), nil
}

// parseContainerImage splits an image of the form [registry/]name[:tag][@digest]
// into its name, tag and digest.
func parseContainerImage(image string) (name, tag, digest string) {
	if idx := strings.Index(image, "@"); idx != -1 {
		digest = image[idx+1:]
		image = image[:idx]
	}

	paths := strings.Split(image, "/")
	lastSegment := paths[len(paths)-1]

	idx := strings.LastIndex(lastSegment, ":")
	if idx == -1 {
		name = lastSegment
		tag = ""
		return
	}

	name = lastSegment[:idx]
	tag = lastSegment[idx+1:]
	return
}

// imageVersion prefers the digest over the tag because the digest decides which image is actually deployed.
func imageVersion(tag, digest string) string {
	if digest != "" {
		return digest
	}
	return tag
}

// FindArtifactVersions parses artifact versions from ECS task definition.
func FindArtifactVersions(taskDefinition types.TaskDefinition) ([]*model.ArtifactVersion, error) {
	if len(taskDefinition.ContainerDefinitions) == 0 {
		return nil, fmt.Errorf("container definition could not be empty")
	}

	// Remove duplicate images.
	imageMap := map[string]struct{}{}
	for _, cd := range taskDefinition.ContainerDefinitions {
		imageMap[*cd.Image] = struct{}{}
	}

	versions := make([]*model.ArtifactVersion, 0, len(imageMap))
	for i := range imageMap {
		name, tag, digest := parseContainerImage(i)
		if name == "" {
			return nil, fmt.Errorf("image name could not be empty")
		}

		versions = append(versions, &model.ArtifactVersion{
			Kind:    model.ArtifactVersion_CONTAINER_IMAGE,
			Version: imageVersion(tag, digest),
			Name:    name,
			Url:     i,
		})
	}

	return versions, nil
}
