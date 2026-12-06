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
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/pipe-cd/piped-plugin-sdk-go/logpersister/logpersistertest"
	"github.com/pipe-cd/piped-plugin-sdk-go/toolregistry/toolregistrytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	kubeconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes_multicluster/config"
)

func TestRunOnTargets_failureDoesNotCancelOtherTargets(t *testing.T) {
	t.Parallel()

	targets := []stageTarget{
		{deployTarget: &sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{Name: "failing"}},
		{deployTarget: &sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{Name: "healthy"}},
	}

	lp := sdk.NewClient(nil, "kubernetes_multicluster", "app-id", "stage-id", logpersistertest.NewTestLogPersister(t), nil).LogPersister()
	status, dtStatuses := runOnTargets(t.Context(), lp, targets,
		func(ctx context.Context, dt *sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig], _ *kubeconfig.KubernetesMultiTarget) sdk.StageStatus {
			if dt.Name == "failing" {
				return sdk.StageStatusFailure
			}
			// The healthy target takes longer than the failing one, and only
			// succeeds if its context is still alive when it finishes.
			select {
			case <-ctx.Done():
				return sdk.StageStatusFailure
			case <-time.After(500 * time.Millisecond):
				return sdk.StageStatusSuccess
			}
		})

	assert.Equal(t, sdk.StageStatusFailure, status)
	assert.ElementsMatch(t, []sdk.DeployTargetStatus{
		{Name: "failing", Status: sdk.StageStatusFailure},
		{Name: "healthy", Status: sdk.StageStatusSuccess},
	}, dtStatuses)
}

func TestRunOnTargets_noTargetsReturnsFailure(t *testing.T) {
	t.Parallel()

	lp := sdk.NewClient(nil, "kubernetes_multicluster", "app-id", "stage-id", logpersistertest.NewTestLogPersister(t), nil).LogPersister()
	called := false
	status, dtStatuses := runOnTargets(t.Context(), lp, nil,
		func(ctx context.Context, dt *sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig], _ *kubeconfig.KubernetesMultiTarget) sdk.StageStatus {
			called = true
			return sdk.StageStatusSuccess
		})

	assert.False(t, called)
	assert.Equal(t, sdk.StageStatusFailure, status)
	assert.Nil(t, dtStatuses)
}

func TestResolveStageTargets(t *testing.T) {
	t.Parallel()

	dts := []*sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{
		{Name: "us"},
		{Name: "eu"},
	}

	testcases := []struct {
		name              string
		dts               []*sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]
		appMultiTargets   []kubeconfig.KubernetesMultiTarget
		stageMultiTargets []string
		wantOK            bool
		wantNames         []string
	}{
		{
			name:   "no deploy targets available",
			dts:    nil,
			wantOK: false,
		},
		{
			name: "app multiTargets do not match any deploy target",
			dts:  dts,
			appMultiTargets: []kubeconfig.KubernetesMultiTarget{
				{Target: kubeconfig.KubernetesMultiTargetDeployTarget{Name: "ap"}},
			},
			wantOK: false,
		},
		{
			name:              "stage multiTargets filter matches no target",
			dts:               dts,
			stageMultiTargets: []string{"non-existent"},
			wantOK:            false,
		},
		{
			name:              "stage multiTargets matches subset",
			dts:               dts,
			stageMultiTargets: []string{"eu"},
			wantOK:            true,
			wantNames:         []string{"eu"},
		},
		{
			name:      "no multiTargets uses all deploy targets",
			dts:       dts,
			wantOK:    true,
			wantNames: []string{"us", "eu"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			lp := sdk.NewClient(nil, "kubernetes_multicluster", "app-id", "stage-id", logpersistertest.NewTestLogPersister(t), nil).LogPersister()
			targets, ok := resolveStageTargets(lp, tc.dts, tc.appMultiTargets, tc.stageMultiTargets)
			assert.Equal(t, tc.wantOK, ok)
			if tc.wantOK {
				names := make([]string, len(targets))
				for i, target := range targets {
					names[i] = target.deployTarget.Name
				}
				assert.Equal(t, tc.wantNames, names)
			} else {
				assert.Nil(t, targets)
			}
		})
	}
}

func TestExecuteStage_NoMatchedTargetsReturnsFailure(t *testing.T) {
	t.Parallel()

	simpleCfg := sdk.LoadApplicationConfigForTest[kubeconfig.KubernetesApplicationSpec](t, filepath.Join("testdata", "simple", "app.pipecd.yaml"), "kubernetes_multicluster")
	podSelectorCfg := sdk.LoadApplicationConfigForTest[kubeconfig.KubernetesApplicationSpec](t, filepath.Join("testdata", "traffic_routing_pod_selector", "app.pipecd.yaml"), "kubernetes_multicluster")
	istioCfg := sdk.LoadApplicationConfigForTest[kubeconfig.KubernetesApplicationSpec](t, filepath.Join("testdata", "traffic_routing_istio", "app.pipecd.yaml"), "kubernetes_multicluster")

	dts := []*sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]{
		{Name: "default"},
	}

	testcases := []struct {
		name        string
		stageName   string
		stageConfig []byte
		appCfg      *sdk.ApplicationConfig[kubeconfig.KubernetesApplicationSpec]
		dts         []*sdk.DeployTarget[kubeconfig.KubernetesDeployTargetConfig]
	}{
		{
			name:        "sync with unmatched stage multiTargets",
			stageName:   StageK8sMultiSync,
			stageConfig: []byte(`{"multiTargets":["non-existent"]}`),
			appCfg:      simpleCfg,
			dts:         dts,
		},
		{
			name:        "primary rollout with unmatched stage multiTargets",
			stageName:   StageK8sMultiPrimaryRollout,
			stageConfig: []byte(`{"multiTargets":["non-existent"]}`),
			appCfg:      simpleCfg,
			dts:         dts,
		},
		{
			name:        "canary rollout with unmatched stage multiTargets",
			stageName:   StageK8sMultiCanaryRollout,
			stageConfig: []byte(`{"multiTargets":["non-existent"]}`),
			appCfg:      simpleCfg,
			dts:         dts,
		},
		{
			name:        "canary clean with unmatched stage multiTargets",
			stageName:   StageK8sMultiCanaryClean,
			stageConfig: []byte(`{"multiTargets":["non-existent"]}`),
			appCfg:      simpleCfg,
			dts:         dts,
		},
		{
			name:        "baseline rollout with unmatched stage multiTargets",
			stageName:   StageK8sMultiBaselineRollout,
			stageConfig: []byte(`{"multiTargets":["non-existent"]}`),
			appCfg:      simpleCfg,
			dts:         dts,
		},
		{
			name:        "baseline clean with unmatched stage multiTargets",
			stageName:   StageK8sMultiBaselineClean,
			stageConfig: []byte(`{"multiTargets":["non-existent"]}`),
			appCfg:      simpleCfg,
			dts:         dts,
		},
		{
			name:        "pod selector traffic routing with unmatched stage multiTargets",
			stageName:   StageK8sMultiTrafficRouting,
			stageConfig: []byte(`{"primary":100,"multiTargets":["non-existent"]}`),
			appCfg:      podSelectorCfg,
			dts:         dts,
		},
		{
			name:        "istio traffic routing with unmatched stage multiTargets",
			stageName:   StageK8sMultiTrafficRouting,
			stageConfig: []byte(`{"primary":50,"canary":50,"multiTargets":["non-existent"]}`),
			appCfg:      istioCfg,
			dts:         dts,
		},
		{
			name:      "rollback with no deploy targets",
			stageName: StageK8sMultiRollback,
			appCfg:    simpleCfg,
			dts:       nil,
		},
	}

	plugin := &Plugin{}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			testRegistry := toolregistrytest.NewTestToolRegistry(t)
			input := &sdk.ExecuteStageInput[kubeconfig.KubernetesApplicationSpec]{
				Request: sdk.ExecuteStageRequest[kubeconfig.KubernetesApplicationSpec]{
					StageName:   tc.stageName,
					StageConfig: tc.stageConfig,
					RunningDeploymentSource: sdk.DeploymentSource[kubeconfig.KubernetesApplicationSpec]{
						CommitHash:        "previous-hash",
						ApplicationConfig: tc.appCfg,
					},
					TargetDeploymentSource: sdk.DeploymentSource[kubeconfig.KubernetesApplicationSpec]{
						CommitHash:        "target-hash",
						ApplicationConfig: tc.appCfg,
					},
					Deployment: sdk.Deployment{
						PipedID:       "piped-id",
						ApplicationID: "app-id",
					},
				},
				Client: sdk.NewClient(nil, "kubernetes_multicluster", "app-id", "stage-id", logpersistertest.NewTestLogPersister(t), testRegistry),
				Logger: zaptest.NewLogger(t),
			}

			res, err := plugin.ExecuteStage(t.Context(), nil, tc.dts, input)
			require.NoError(t, err)
			assert.Equal(t, sdk.StageStatusFailure, res.Status)
		})
	}
}
