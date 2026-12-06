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
	"context"
	"io"
	"maps"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/provider"
)

type fakeLogPersister struct{}

func (f *fakeLogPersister) Write(p []byte) (int, error) { return len(p), nil }
func (f *fakeLogPersister) Info(string)                 {}
func (f *fakeLogPersister) Infof(string, ...any)        {}
func (f *fakeLogPersister) Success(string)              {}
func (f *fakeLogPersister) Successf(string, ...any)     {}
func (f *fakeLogPersister) Error(string)                {}
func (f *fakeLogPersister) Errorf(string, ...any)       {}
func (f *fakeLogPersister) Complete(time.Duration) error {
	return nil
}

type fakeMetadataStore struct {
	mu     sync.Mutex
	plugin map[string]string
	stage  map[string]string
}

func newFakeMetadataStore() *fakeMetadataStore {
	return &fakeMetadataStore{
		plugin: make(map[string]string),
		stage:  make(map[string]string),
	}
}

func (f *fakeMetadataStore) GetDeploymentPluginMetadata(_ context.Context, key string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.plugin[key]
	return v, ok, nil
}

func (f *fakeMetadataStore) PutDeploymentPluginMetadata(_ context.Context, key, value string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.plugin[key] = value
	return nil
}

func (f *fakeMetadataStore) PutStageMetadataMulti(_ context.Context, metadata map[string]string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	maps.Copy(f.stage, metadata)
	return nil
}

type mockLambdaClient struct {
	isFunctionExistFn          func(ctx context.Context, name string) (bool, error)
	createFunctionFn           func(ctx context.Context, fm provider.FunctionManifest) error
	createFunctionFromSourceFn func(ctx context.Context, fm provider.FunctionManifest, zip io.Reader) error
	updateFunctionFn           func(ctx context.Context, fm provider.FunctionManifest) error
	updateFunctionFromSourceFn func(ctx context.Context, fm provider.FunctionManifest, zip io.Reader) error
	publishFunctionFn          func(ctx context.Context, fm provider.FunctionManifest) (string, error)
	listFunctionsFn            func(ctx context.Context) ([]types.FunctionConfiguration, error)
	getFunctionFn              func(ctx context.Context, functionName string) (*lambda.GetFunctionOutput, error)
	getTrafficConfigFn         func(ctx context.Context, fm provider.FunctionManifest) (provider.RoutingTrafficConfig, error)
	createTrafficConfigFn      func(ctx context.Context, fm provider.FunctionManifest, version string) error
	updateTrafficConfigFn      func(ctx context.Context, fm provider.FunctionManifest, routingTraffic provider.RoutingTrafficConfig) error
}

var _ provider.Client = (*mockLambdaClient)(nil)

func (m *mockLambdaClient) IsFunctionExist(ctx context.Context, name string) (bool, error) {
	return m.isFunctionExistFn(ctx, name)
}
func (m *mockLambdaClient) CreateFunction(ctx context.Context, fm provider.FunctionManifest) error {
	return m.createFunctionFn(ctx, fm)
}
func (m *mockLambdaClient) CreateFunctionFromSource(ctx context.Context, fm provider.FunctionManifest, zip io.Reader) error {
	return m.createFunctionFromSourceFn(ctx, fm, zip)
}
func (m *mockLambdaClient) UpdateFunction(ctx context.Context, fm provider.FunctionManifest) error {
	return m.updateFunctionFn(ctx, fm)
}
func (m *mockLambdaClient) UpdateFunctionFromSource(ctx context.Context, fm provider.FunctionManifest, zip io.Reader) error {
	return m.updateFunctionFromSourceFn(ctx, fm, zip)
}
func (m *mockLambdaClient) PublishFunction(ctx context.Context, fm provider.FunctionManifest) (string, error) {
	return m.publishFunctionFn(ctx, fm)
}
func (m *mockLambdaClient) ListFunctions(ctx context.Context) ([]types.FunctionConfiguration, error) {
	return m.listFunctionsFn(ctx)
}
func (m *mockLambdaClient) GetFunction(ctx context.Context, functionName string) (*lambda.GetFunctionOutput, error) {
	return m.getFunctionFn(ctx, functionName)
}
func (m *mockLambdaClient) GetTrafficConfig(ctx context.Context, fm provider.FunctionManifest) (provider.RoutingTrafficConfig, error) {
	return m.getTrafficConfigFn(ctx, fm)
}
func (m *mockLambdaClient) CreateTrafficConfig(ctx context.Context, fm provider.FunctionManifest, version string) error {
	return m.createTrafficConfigFn(ctx, fm, version)
}
func (m *mockLambdaClient) UpdateTrafficConfig(ctx context.Context, fm provider.FunctionManifest, routingTraffic provider.RoutingTrafficConfig) error {
	return m.updateTrafficConfigFn(ctx, fm, routingTraffic)
}
