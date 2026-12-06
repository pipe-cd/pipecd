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

package provider

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"sigs.k8s.io/yaml"
)

const (
	// VersionV1Beta1 is the supported apiVersion for LambdaFunction manifests.
	VersionV1Beta1 = "pipecd.dev/v1beta1"
	// FunctionManifestKind is the expected kind for LambdaFunction manifests.
	FunctionManifestKind = "LambdaFunction"

	// Memory, timeout, and ephemeral storage limits defined by AWS Lambda.
	memoryLowerLimit           = 1
	timeoutLowerLimit          = 1
	timeoutUpperLimit          = 900
	ephemeralStorageLowerLimit = 512
	ephemeralStorageUpperLimit = 10240
)

// FunctionManifest represents a PipeCD LambdaFunction manifest file.
type FunctionManifest struct {
	Kind       string               `json:"kind"`
	APIVersion string               `json:"apiVersion,omitempty"`
	Spec       FunctionManifestSpec `json:"spec"`
}

func (fm *FunctionManifest) validate() error {
	if fm.APIVersion != VersionV1Beta1 {
		return fmt.Errorf("unsupported version: %s", fm.APIVersion)
	}
	if fm.Kind != FunctionManifestKind {
		return fmt.Errorf("invalid manifest kind given: %s", fm.Kind)
	}
	return fm.Spec.validate()
}

// FunctionManifestSpec contains configuration for a LambdaFunction.
type FunctionManifestSpec struct {
	Name             string            `json:"name"`
	Role             string            `json:"role"`
	ImageURI         string            `json:"image,omitempty"`
	S3Bucket         string            `json:"s3Bucket,omitempty"`
	S3Key            string            `json:"s3Key,omitempty"`
	S3ObjectVersion  string            `json:"s3ObjectVersion,omitempty"`
	SourceCode       SourceCode        `json:"source,omitempty"`
	Handler          string            `json:"handler,omitempty"`
	Architectures    []Architecture    `json:"architectures,omitempty"`
	EphemeralStorage *EphemeralStorage `json:"ephemeralStorage,omitempty"`
	Runtime          string            `json:"runtime,omitempty"`
	Memory           int32             `json:"memory"`
	Timeout          int32             `json:"timeout"`
	Tags             map[string]string `json:"tags,omitempty"`
	Environments     map[string]string `json:"environments,omitempty"`
	VPCConfig        *VPCConfig        `json:"vpcConfig,omitempty"`
	Layers           []string          `json:"layers,omitempty"`
}

// VPCConfig specifies VPC security groups and subnets for a Lambda function.
type VPCConfig struct {
	SecurityGroupIDs []string `json:"securityGroupIds,omitempty"`
	SubnetIDs        []string `json:"subnetIds,omitempty"`
}

func (fmp FunctionManifestSpec) validate() error {
	if fmp.Name == "" {
		return fmt.Errorf("lambda function is missing")
	}
	if fmp.ImageURI == "" && fmp.S3Bucket == "" {
		if err := fmp.SourceCode.validate(); err != nil {
			return err
		}
	}
	if fmp.ImageURI == "" {
		if fmp.Handler == "" {
			return fmt.Errorf("handler is missing")
		}
		if fmp.Runtime == "" {
			return fmt.Errorf("runtime is missing")
		}
	}
	for _, arch := range fmp.Architectures {
		if err := arch.validate(); err != nil {
			return fmt.Errorf("architecture is invalid: %w", err)
		}
	}
	if fmp.EphemeralStorage != nil {
		if err := fmp.EphemeralStorage.validate(); err != nil {
			return fmt.Errorf("ephemeral storage is invalid: %w", err)
		}
	}
	if fmp.Role == "" {
		return fmt.Errorf("role is missing")
	}
	if fmp.Memory < memoryLowerLimit {
		return fmt.Errorf("memory is missing")
	}
	if fmp.Timeout < timeoutLowerLimit || fmp.Timeout > timeoutUpperLimit {
		return fmt.Errorf("timeout is missing or out of range")
	}
	return nil
}

// SourceCode describes a Git repository source to zip and upload as Lambda code.
type SourceCode struct {
	Git  string `json:"git,omitempty"`
	Ref  string `json:"ref,omitempty"`
	Path string `json:"path,omitempty"`
}

func (sc SourceCode) validate() error {
	if sc.Git == "" {
		return fmt.Errorf("remote git source is missing")
	}
	if sc.Ref == "" {
		return fmt.Errorf("source ref is missing")
	}
	return nil
}

// Architecture defines an instruction set architecture ("x86_64" or "arm64").
type Architecture struct {
	Name string `json:"name"`
}

func (a Architecture) validate() error {
	if a.Name != "x86_64" && a.Name != "arm64" {
		return fmt.Errorf("architecture is invalid")
	}
	return nil
}

// EphemeralStorage configures the /tmp filesystem size for a Lambda function.
type EphemeralStorage struct {
	Size int32 `json:"size,omitempty"`
}

func (es EphemeralStorage) validate() error {
	if es.Size < ephemeralStorageLowerLimit || es.Size > ephemeralStorageUpperLimit {
		return fmt.Errorf("ephemeral storage is out of range")
	}
	return nil
}

func loadFunctionManifest(path string) (FunctionManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return FunctionManifest{}, err
	}
	return ParseFunctionManifest(data)
}

// ParseFunctionManifest unmarshals and validates a LambdaFunction manifest.
func ParseFunctionManifest(data []byte) (FunctionManifest, error) {
	var obj FunctionManifest
	if err := yaml.Unmarshal(data, &obj); err != nil {
		return FunctionManifest{}, err
	}
	if err := obj.validate(); err != nil {
		return FunctionManifest{}, err
	}
	return obj, nil
}

// ParseContainerImage parses an image reference of the form [registry/]name[:tag][@digest].
func ParseContainerImage(image string) (name, tag, digest string) {
	ref := image
	if idx := strings.Index(ref, "@"); idx != -1 {
		digest = ref[idx+1:]
		ref = ref[:idx]
	}

	paths := strings.Split(ref, "/")
	name = paths[len(paths)-1]
	if idx := strings.LastIndex(name, ":"); idx != -1 {
		tag = name[idx+1:]
		name = name[:idx]
	}
	return name, tag, digest
}

// FindArtifactVersions extracts deployable artifact versions from a LambdaFunction manifest.
func FindArtifactVersions(fm FunctionManifest) ([]sdk.ArtifactVersion, error) {
	if fm.Spec.ImageURI != "" {
		name, tag, digest := ParseContainerImage(fm.Spec.ImageURI)
		if name == "" {
			return nil, fmt.Errorf("image name could not be empty")
		}
		version := tag
		if digest != "" {
			version = digest
		}
		return []sdk.ArtifactVersion{
			{
				Version: version,
				Name:    name,
				URL:     fm.Spec.ImageURI,
			},
		}, nil
	}

	if fm.Spec.S3ObjectVersion != "" {
		return []sdk.ArtifactVersion{
			{
				Version: fm.Spec.S3ObjectVersion,
				Name:    fm.Spec.S3Key,
				URL:     fmt.Sprintf("https://console.aws.amazon.com/s3/object/%s?prefix=%s", fm.Spec.S3Bucket, fm.Spec.S3Key),
			},
		}, nil
	}

	if fm.Spec.SourceCode.Ref != "" {
		host, repoPath, scheme, err := parseGitURL(fm.Spec.SourceCode.Git)
		if err != nil {
			return nil, err
		}

		var gitURL string
		switch host {
		case "github.com", "gitlab.com":
			gitURL = fmt.Sprintf("%s://%s/%s/commit/%s", scheme, host, repoPath, fm.Spec.SourceCode.Ref)
		case "bitbucket.org":
			gitURL = fmt.Sprintf("%s://%s/%s/commits/%s", scheme, host, repoPath, fm.Spec.SourceCode.Ref)
		default:
			gitURL = ""
			repoPath = ""
		}

		return []sdk.ArtifactVersion{
			{
				Version: fm.Spec.SourceCode.Ref,
				Name:    repoPath,
				URL:     gitURL,
			},
		}, nil
	}

	return nil, fmt.Errorf("couldn't determine artifact versions")
}

func parseGitURL(raw string) (host, repoPath, scheme string, err error) {
	// Handle SCP-style Git URLs such as git@github.com:org/repo.git
	if !strings.Contains(raw, "://") && strings.Contains(raw, ":") && strings.Contains(raw, "@") {
		atIdx := strings.Index(raw, "@")
		colonIdx := strings.Index(raw[atIdx+1:], ":")
		if colonIdx > 0 {
			host = raw[atIdx+1 : atIdx+1+colonIdx]
			repoPath = strings.Trim(raw[atIdx+1+colonIdx+1:], "/")
			repoPath = strings.TrimSuffix(repoPath, ".git")
			return host, repoPath, "https", nil
		}
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", "", "", err
	}
	if u.Host == "" {
		return "", "", "", fmt.Errorf("invalid git url %q: missing host", raw)
	}

	scheme = "https"
	if u.Scheme != "" && u.Scheme != "ssh" {
		scheme = u.Scheme
	}
	repoPath = strings.Trim(u.Path, "/")
	repoPath = strings.TrimSuffix(repoPath, ".git")
	return u.Host, repoPath, scheme, nil
}

// ConvertToManifest builds a FunctionManifest view from an AWS GetFunction response.
func ConvertToManifest(f *lambda.GetFunctionOutput) FunctionManifest {
	if f == nil || f.Configuration == nil {
		return FunctionManifest{}
	}
	fc := f.Configuration

	architectures := make([]Architecture, 0, len(fc.Architectures))
	for _, arch := range fc.Architectures {
		architectures = append(architectures, Architecture{Name: string(arch)})
	}

	layerArns := make([]string, 0, len(fc.Layers))
	for _, layer := range fc.Layers {
		if layer.Arn != nil {
			layerArns = append(layerArns, *layer.Arn)
		}
	}

	m := FunctionManifest{
		Kind:       FunctionManifestKind,
		APIVersion: VersionV1Beta1,
		Spec: FunctionManifestSpec{
			Name:          aws.ToString(fc.FunctionName),
			Architectures: architectures,
			Runtime:       string(fc.Runtime),
			Memory:        aws.ToInt32(fc.MemorySize),
			Timeout:       aws.ToInt32(fc.Timeout),
			Tags:          f.Tags,
			Layers:        layerArns,
		},
	}

	if fc.Role != nil {
		m.Spec.Role = *fc.Role
	}
	if f.Code != nil && f.Code.ImageUri != nil {
		m.Spec.ImageURI = *f.Code.ImageUri
	}
	if fc.Handler != nil {
		m.Spec.Handler = *fc.Handler
	}
	if fc.EphemeralStorage != nil && fc.EphemeralStorage.Size != nil {
		m.Spec.EphemeralStorage = &EphemeralStorage{
			Size: *fc.EphemeralStorage.Size,
		}
	}
	if fc.Environment != nil {
		m.Spec.Environments = fc.Environment.Variables
	}
	if fc.VpcConfig != nil {
		m.Spec.VPCConfig = &VPCConfig{
			SecurityGroupIDs: fc.VpcConfig.SecurityGroupIds,
			SubnetIDs:        fc.VpcConfig.SubnetIds,
		}
	}

	return m
}
