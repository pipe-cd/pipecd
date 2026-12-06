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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	lambdaconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/provider"
)

func TestConfigureTrafficRouting(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		trafficCfg provider.RoutingTrafficConfig
		version    string
		percent    int
		wantOK     bool
		want       provider.RoutingTrafficConfig
	}{
		{
			name:       "missing primary returns false",
			trafficCfg: provider.RoutingTrafficConfig{},
			version:    "2",
			percent:    50,
			wantOK:     false,
		},
		{
			name: "split from existing single primary",
			trafficCfg: provider.RoutingTrafficConfig{
				provider.TrafficPrimaryVersionKeyName: {Version: "1", Percent: 100},
			},
			version: "2",
			percent: 30,
			wantOK:  true,
			want: provider.RoutingTrafficConfig{
				provider.TrafficPrimaryVersionKeyName:   {Version: "2", Percent: 30},
				provider.TrafficSecondaryVersionKeyName: {Version: "1", Percent: 70},
			},
		},
		{
			name: "promote same primary updates secondary percent",
			trafficCfg: provider.RoutingTrafficConfig{
				provider.TrafficPrimaryVersionKeyName:   {Version: "2", Percent: 30},
				provider.TrafficSecondaryVersionKeyName: {Version: "1", Percent: 70},
			},
			version: "2",
			percent: 100,
			wantOK:  true,
			want: provider.RoutingTrafficConfig{
				provider.TrafficPrimaryVersionKeyName:   {Version: "2", Percent: 100},
				provider.TrafficSecondaryVersionKeyName: {Version: "1", Percent: 0},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ok := configureTrafficRouting(tc.trafficCfg, tc.version, tc.percent)
			assert.Equal(t, tc.wantOK, ok)
			if tc.wantOK {
				assert.Equal(t, tc.want, tc.trafficCfg)
			}
		})
	}
}

func TestSyncFunction_FirstDeployCreatesFunctionAndAlias(t *testing.T) {
	t.Parallel()

	var created, createdAliasVersion string
	client := &mockLambdaClient{
		isFunctionExistFn: func(_ context.Context, _ string) (bool, error) {
			return false, nil
		},
		createFunctionFn: func(_ context.Context, fm provider.FunctionManifest) error {
			created = fm.Spec.Name
			return nil
		},
		publishFunctionFn: func(_ context.Context, _ provider.FunctionManifest) (string, error) {
			return "1", nil
		},
		getTrafficConfigFn: func(_ context.Context, _ provider.FunctionManifest) (provider.RoutingTrafficConfig, error) {
			return nil, provider.ErrNotFound
		},
		createTrafficConfigFn: func(_ context.Context, _ provider.FunctionManifest, version string) error {
			createdAliasVersion = version
			return nil
		},
	}

	fm := provider.FunctionManifest{
		Spec: provider.FunctionManifestSpec{
			Name:     "my-fn",
			Role:     "role",
			ImageURI: "img:v1",
			Memory:   128,
			Timeout:  10,
		},
	}

	ok := syncFunction(context.Background(), &fakeLogPersister{}, zap.NewNop(), newFakeMetadataStore(), client, fm, "", nil, 1, time.Millisecond)
	assert.True(t, ok)
	assert.Equal(t, "my-fn", created)
	assert.Equal(t, "1", createdAliasVersion)
}

func TestCanaryRolloutAndPromoteAndRollback(t *testing.T) {
	t.Parallel()

	fm := provider.FunctionManifest{
		Spec: provider.FunctionManifestSpec{
			Name:     "my-fn",
			Role:     "role",
			ImageURI: "img:v2",
			Memory:   128,
			Timeout:  10,
		},
	}
	md := newFakeMetadataStore()
	var updatedTraffic provider.RoutingTrafficConfig
	var updatedConfigOnRollback bool

	client := &mockLambdaClient{
		isFunctionExistFn: func(_ context.Context, _ string) (bool, error) {
			return true, nil
		},
		updateFunctionFn: func(_ context.Context, fm provider.FunctionManifest) error {
			if fm.Spec.ImageURI == "img:v1" {
				updatedConfigOnRollback = true
			}
			return nil
		},
		publishFunctionFn: func(_ context.Context, _ provider.FunctionManifest) (string, error) {
			return "2", nil
		},
		getTrafficConfigFn: func(_ context.Context, _ provider.FunctionManifest) (provider.RoutingTrafficConfig, error) {
			return provider.RoutingTrafficConfig{
				provider.TrafficPrimaryVersionKeyName: {Version: "1", Percent: 100},
			}, nil
		},
		updateTrafficConfigFn: func(_ context.Context, _ provider.FunctionManifest, routingTraffic provider.RoutingTrafficConfig) error {
			updatedTraffic = routingTraffic
			return nil
		},
	}

	ok := canaryRollout(context.Background(), &fakeLogPersister{}, zap.NewNop(), md, client, fm, "commit-v1", nil, 1, time.Millisecond)
	require.True(t, ok)

	v, found, err := md.GetDeploymentPluginMetadata(context.Background(), rolloutVersionMetadataKey("my-fn"))
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "2", v)

	ok = promoteFunction(context.Background(), &fakeLogPersister{}, zap.NewNop(), md, client, fm, "commit-v1", lambdaconfig.PromoteStageOptions{
		Percent: lambdaconfig.Percentage{Number: 20},
	})
	require.True(t, ok)
	assert.Equal(t, "20", md.stage[promotePercentageMetadataKey])
	assert.Equal(t, provider.RoutingTrafficConfig{
		provider.TrafficPrimaryVersionKeyName:   {Version: "2", Percent: 20},
		provider.TrafficSecondaryVersionKeyName: {Version: "1", Percent: 80},
	}, updatedTraffic)

	prevFM := fm
	prevFM.Spec.ImageURI = "img:v1"
	ok = rollbackFunction(context.Background(), &fakeLogPersister{}, md, client, prevFM, "commit-v1", nil)
	require.True(t, ok)
	assert.True(t, updatedConfigOnRollback)
	assert.Equal(t, provider.RoutingTrafficConfig{
		provider.TrafficPrimaryVersionKeyName:   {Version: "1", Percent: 100},
		provider.TrafficSecondaryVersionKeyName: {Version: "2", Percent: 0},
	}, updatedTraffic)
}

func TestSaveOriginalTrafficConfig_PreservesFirstSnapshotAcrossRetries(t *testing.T) {
	t.Parallel()

	md := newFakeMetadataStore()
	callCount := 0
	client := &mockLambdaClient{
		getTrafficConfigFn: func(_ context.Context, _ provider.FunctionManifest) (provider.RoutingTrafficConfig, error) {
			callCount++
			if callCount == 1 {
				return provider.RoutingTrafficConfig{
					provider.TrafficPrimaryVersionKeyName: {Version: "1", Percent: 100},
				}, nil
			}
			// Simulate retry observing the already-updated candidate traffic.
			return provider.RoutingTrafficConfig{
				provider.TrafficPrimaryVersionKeyName:   {Version: "2", Percent: 100},
				provider.TrafficSecondaryVersionKeyName: {Version: "1", Percent: 0},
			}, nil
		},
	}

	fm := provider.FunctionManifest{Spec: provider.FunctionManifestSpec{Name: "my-fn"}}

	cfg1, found1, err := saveOriginalTrafficConfig(context.Background(), &fakeLogPersister{}, md, client, fm, "commit-1")
	require.NoError(t, err)
	require.True(t, found1)
	assert.Equal(t, "1", cfg1[provider.TrafficPrimaryVersionKeyName].Version)

	cfg2, found2, err := saveOriginalTrafficConfig(context.Background(), &fakeLogPersister{}, md, client, fm, "commit-1")
	require.NoError(t, err)
	require.True(t, found2)
	assert.Equal(t, "2", cfg2[provider.TrafficPrimaryVersionKeyName].Version)

	raw, ok, err := md.GetDeploymentPluginMetadata(context.Background(), originalTrafficMetadataKey("commit-1"))
	require.NoError(t, err)
	require.True(t, ok)
	var saved provider.RoutingTrafficConfig
	require.NoError(t, saved.Decode([]byte(raw)))
	assert.Equal(t, provider.RoutingTrafficConfig{
		provider.TrafficPrimaryVersionKeyName: {Version: "1", Percent: 100},
	}, saved)
}
