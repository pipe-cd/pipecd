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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"path/filepath"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"

	lambdaconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/config"
)

const (
	// DefaultAliasName is the Lambda alias name managed by PipeCD traffic routing.
	DefaultAliasName = "Service"
	// RequestRetryTime is the number of retry attempts for transient Lambda updates/publishing.
	RequestRetryTime = 3
	// RetryIntervalDuration is the constant wait duration between Lambda API retries.
	RetryIntervalDuration = 1 * time.Minute

	LabelManagedBy    = "pipecd-dev-managed-by"
	LabelPiped        = "pipecd-dev-piped"
	LabelApplication  = "pipecd-dev-application"
	LabelCommitHash   = "pipecd-dev-commit-hash"
	LabelArtifactHash = "pipecd-dev-artifact-hash"
	ManagedByPiped    = "piped"
)

// ErrNotFound is returned when the requested Lambda function or alias does not exist.
var ErrNotFound = errors.New("lambda resource not found")

// Client defines the AWS Lambda operations used by the plugin.
type Client interface {
	IsFunctionExist(ctx context.Context, name string) (bool, error)
	CreateFunction(ctx context.Context, fm FunctionManifest) error
	CreateFunctionFromSource(ctx context.Context, fm FunctionManifest, zip io.Reader) error
	UpdateFunction(ctx context.Context, fm FunctionManifest) error
	UpdateFunctionFromSource(ctx context.Context, fm FunctionManifest, zip io.Reader) error
	PublishFunction(ctx context.Context, fm FunctionManifest) (version string, err error)
	ListFunctions(ctx context.Context) ([]types.FunctionConfiguration, error)
	GetFunction(ctx context.Context, functionName string) (*lambda.GetFunctionOutput, error)
	GetTrafficConfig(ctx context.Context, fm FunctionManifest) (RoutingTrafficConfig, error)
	CreateTrafficConfig(ctx context.Context, fm FunctionManifest, version string) error
	UpdateTrafficConfig(ctx context.Context, fm FunctionManifest, routingTraffic RoutingTrafficConfig) error
}

// Registry returns cached Lambda clients keyed by deploy target name.
type Registry interface {
	Client(name string, cfg lambdaconfig.DeployTargetConfig, logger *zap.Logger) (Client, error)
}

type registry struct {
	clients map[string]Client
	mu      sync.RWMutex
	group   singleflight.Group
}

var defaultRegistry = &registry{
	clients: make(map[string]Client),
}

// DefaultRegistry returns the shared Client registry.
func DefaultRegistry() Registry {
	return defaultRegistry
}

func (r *registry) Client(name string, cfg lambdaconfig.DeployTargetConfig, logger *zap.Logger) (Client, error) {
	r.mu.RLock()
	c, ok := r.clients[name]
	r.mu.RUnlock()
	if ok {
		return c, nil
	}

	v, err, _ := r.group.Do(name, func() (any, error) {
		r.mu.RLock()
		if c, ok := r.clients[name]; ok {
			r.mu.RUnlock()
			return c, nil
		}
		r.mu.RUnlock()

		c, err := newClient(cfg.Region, cfg.Profile, cfg.CredentialsFile, cfg.RoleARN, cfg.TokenFile, logger)
		if err != nil {
			return nil, err
		}

		r.mu.Lock()
		r.clients[name] = c
		r.mu.Unlock()
		return c, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(Client), nil
}

// LoadFunctionManifest reads and validates the LambdaFunction manifest at appDir/functionManifestFile.
func LoadFunctionManifest(appDir, functionManifestFile string) (FunctionManifest, error) {
	path := filepath.Join(appDir, functionManifestFile)
	return loadFunctionManifest(path)
}

// InjectManagementTags sets PipeCD management tags on fm without mutating caller maps.
func InjectManagementTags(fm *FunctionManifest, pipedID, appID, commitHash string) {
	tags := make(map[string]string, len(fm.Spec.Tags)+5)
	maps.Copy(tags, fm.Spec.Tags)
	tags[LabelManagedBy] = ManagedByPiped
	tags[LabelPiped] = pipedID
	tags[LabelApplication] = appID
	tags[LabelCommitHash] = commitHash
	tags[LabelArtifactHash] = ArtifactHash(*fm)
	fm.Spec.Tags = tags
}

// ArtifactHash returns a deterministic short hash of the function's deployable code/artifact source.
func ArtifactHash(fm FunctionManifest) string {
	payload, _ := json.Marshal(struct {
		ImageURI        string     `json:"image,omitempty"`
		S3Bucket        string     `json:"s3Bucket,omitempty"`
		S3Key           string     `json:"s3Key,omitempty"`
		S3ObjectVersion string     `json:"s3ObjectVersion,omitempty"`
		SourceCode      SourceCode `json:"source,omitempty"`
	}{
		ImageURI:        fm.Spec.ImageURI,
		S3Bucket:        fm.Spec.S3Bucket,
		S3Key:           fm.Spec.S3Key,
		S3ObjectVersion: fm.Spec.S3ObjectVersion,
		SourceCode:      fm.Spec.SourceCode,
	})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:8])
}

// IsManagementTagKey reports whether key is one of the PipeCD-managed AWS tags.
func IsManagementTagKey(key string) bool {
	switch key {
	case LabelManagedBy, LabelPiped, LabelApplication, LabelCommitHash, LabelArtifactHash:
		return true
	default:
		return false
	}
}
