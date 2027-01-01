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

package deployment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	schema "k8s.io/apimachinery/pkg/runtime/schema"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/pipe-cd/piped-plugin-sdk-go/logpersister/logpersistertest"
	"github.com/pipe-cd/piped-plugin-sdk-go/toolregistry/toolregistrytest"

	kubeConfigPkg "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes/config"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/kubernetes/provider"
)

func TestPlugin_executeK8sPrimaryRolloutStage(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	// initialize tool registry
	testRegistry := toolregistrytest.NewTestToolRegistry(t)

	// read the application config from the example file
	appCfg := sdk.LoadApplicationConfigForTest[kubeConfigPkg.KubernetesApplicationSpec](t, filepath.Join("testdata", "primary_rollout", "app.pipecd.yaml"), "kubernetes")

	input := &sdk.ExecuteStageInput[kubeConfigPkg.KubernetesApplicationSpec]{
		Request: sdk.ExecuteStageRequest[kubeConfigPkg.KubernetesApplicationSpec]{
			StageName:   "K8S_PRIMARY_ROLLOUT",
			StageConfig: []byte(`{}`),
			TargetDeploymentSource: sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
				ApplicationDirectory:      filepath.Join("testdata", "simple"),
				CommitHash:                "0123456789",
				ApplicationConfig:         appCfg,
				ApplicationConfigFilename: "app.pipecd.yaml",
			},
			Deployment: sdk.Deployment{
				PipedID:       "piped-id",
				ApplicationID: "app-id",
			},
		},
		Client: sdk.NewClient(nil, "kubernetes", "", "", logpersistertest.NewTestLogPersister(t), testRegistry),
		Logger: zaptest.NewLogger(t),
	}

	// initialize deploy target config and dynamic client for assertions with envtest
	dtConfig, dynamicClient := setupTestDeployTargetConfigAndDynamicClient(t)

	plugin := &Plugin{}

	status := plugin.executeK8sPrimaryRolloutStage(ctx, input, []*sdk.DeployTarget[kubeConfigPkg.KubernetesDeployTargetConfig]{
		{
			Name:   "default",
			Config: *dtConfig,
		},
	})

	assert.Equal(t, sdk.StageStatusSuccess, status)

	// Assert that Deployment and Service resources are created and have expected labels/annotations.
	deploymentRes := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	deployment, err := dynamicClient.Resource(deploymentRes).Namespace("default").Get(ctx, "simple", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("failed to get deployment: %v", err)
	}
	assert.Equal(t, "simple", deployment.GetName())
	assert.Equal(t, "simple", deployment.GetLabels()["app"])
	assert.Equal(t, "primary", deployment.GetLabels()["pipecd.dev/variant"])
	assert.Equal(t, "primary", deployment.GetAnnotations()["pipecd.dev/variant"])

	serviceRes := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "services"}
	service, err := dynamicClient.Resource(serviceRes).Namespace("default").Get(ctx, "simple", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("failed to get service: %v", err)
	}
	assert.Equal(t, "simple", service.GetName())
}

func TestPlugin_executeK8sPrimaryRolloutStage_withIstio(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	// initialize tool registry
	testRegistry := toolregistrytest.NewTestToolRegistry(t)

	// read the application config from the example file
	appCfg := sdk.LoadApplicationConfigForTest[kubeConfigPkg.KubernetesApplicationSpec](t, filepath.Join("testdata", "primary_rollout_istio", "app.pipecd.yaml"), "kubernetes")

	// initialize deploy target config and dynamic client for assertions with envtest
	dtConfig, dynamicClient := setupTestDeployTargetConfigAndDynamicClient(t)

	// install istio
	installIstioCRDs(t, dtConfig)

	// execute k8s sync stage
	{
		input := &sdk.ExecuteStageInput[kubeConfigPkg.KubernetesApplicationSpec]{
			Request: sdk.ExecuteStageRequest[kubeConfigPkg.KubernetesApplicationSpec]{
				StageName:   "K8S_SYNC",
				StageConfig: []byte(``),
				TargetDeploymentSource: sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
					ApplicationDirectory:      filepath.Join("testdata", "primary_rollout_istio"),
					CommitHash:                "0123456789",
					ApplicationConfig:         appCfg,
					ApplicationConfigFilename: "app.pipecd.yaml",
				},
				Deployment: sdk.Deployment{
					PipedID:       "piped-id",
					ApplicationID: "app-id",
				},
			},
			Client: sdk.NewClient(nil, "kubernetes", "", "", logpersistertest.NewTestLogPersister(t), testRegistry),
			Logger: zaptest.NewLogger(t),
		}

		plugin := &Plugin{}

		status := plugin.executeK8sSyncStage(ctx, input, []*sdk.DeployTarget[kubeConfigPkg.KubernetesDeployTargetConfig]{
			{
				Name:   "default",
				Config: *dtConfig,
			},
		})

		assert.Equal(t, sdk.StageStatusSuccess, status)

		// check the existence of deployment, service, virtual service
		_, err := dynamicClient.Resource(schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}).Namespace("default").Get(ctx, "traffic-test", metav1.GetOptions{})
		assert.NoError(t, err)
		_, err = dynamicClient.Resource(schema.GroupVersionResource{Group: "", Version: "v1", Resource: "services"}).Namespace("default").Get(ctx, "traffic-test", metav1.GetOptions{})
		assert.NoError(t, err)
		verifyVirtualServiceRouting(t, dynamicClient, "traffic-test-vs-primary", []expectedRoute{
			{
				host:   "traffic-test",
				subset: "primary",
				weight: 100,
			},
		})
	}

	// execute canary stage
	{
		input := &sdk.ExecuteStageInput[kubeConfigPkg.KubernetesApplicationSpec]{
			Request: sdk.ExecuteStageRequest[kubeConfigPkg.KubernetesApplicationSpec]{
				StageName:   "K8S_CANARY_ROLLOUT",
				StageConfig: []byte(`{"replicas": "100%"}`),
				TargetDeploymentSource: sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
					ApplicationDirectory:      filepath.Join("testdata", "primary_rollout_istio"),
					CommitHash:                "0123456789",
					ApplicationConfig:         appCfg,
					ApplicationConfigFilename: "app.pipecd.yaml",
				},
				Deployment: sdk.Deployment{
					PipedID:       "piped-id",
					ApplicationID: "app-id",
				},
			},
			Client: sdk.NewClient(nil, "kubernetes", "", "", logpersistertest.NewTestLogPersister(t), testRegistry),
			Logger: zaptest.NewLogger(t),
		}

		plugin := &Plugin{}

		status := plugin.executeK8sCanaryRolloutStage(ctx, input, []*sdk.DeployTarget[kubeConfigPkg.KubernetesDeployTargetConfig]{
			{
				Name:   "default",
				Config: *dtConfig,
			},
		})

		assert.Equal(t, sdk.StageStatusSuccess, status)

		// check the existence of deployment, service, virtual service
		_, err := dynamicClient.Resource(schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}).Namespace("default").Get(ctx, "traffic-test", metav1.GetOptions{})
		assert.NoError(t, err)
		_, err = dynamicClient.Resource(schema.GroupVersionResource{Group: "", Version: "v1", Resource: "services"}).Namespace("default").Get(ctx, "traffic-test", metav1.GetOptions{})
		assert.NoError(t, err)
		_, err = dynamicClient.Resource(schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}).Namespace("default").Get(ctx, "traffic-test-canary", metav1.GetOptions{})
		assert.NoError(t, err)
		verifyVirtualServiceRouting(t, dynamicClient, "traffic-test-vs-primary", []expectedRoute{
			{
				host:   "traffic-test",
				subset: "primary",
				weight: 100,
			},
		})
	}

	// execute traffic routing stage
	{
		input := &sdk.ExecuteStageInput[kubeConfigPkg.KubernetesApplicationSpec]{
			Request: sdk.ExecuteStageRequest[kubeConfigPkg.KubernetesApplicationSpec]{
				StageName:   "K8S_TRAFFIC_ROUTING",
				StageConfig: []byte(`{"canary": "30%"}`),
				TargetDeploymentSource: sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
					ApplicationDirectory:      filepath.Join("testdata", "primary_rollout_istio"),
					CommitHash:                "0123456789",
					ApplicationConfig:         appCfg,
					ApplicationConfigFilename: "app.pipecd.yaml",
				},
				Deployment: sdk.Deployment{
					PipedID:       "piped-id",
					ApplicationID: "app-id",
				},
			},
			Client: sdk.NewClient(nil, "kubernetes", "", "", logpersistertest.NewTestLogPersister(t), testRegistry),
			Logger: zaptest.NewLogger(t),
		}

		plugin := &Plugin{}

		status := plugin.executeK8sTrafficRoutingStage(ctx, input, []*sdk.DeployTarget[kubeConfigPkg.KubernetesDeployTargetConfig]{
			{
				Name:   "default",
				Config: *dtConfig,
			},
		})

		assert.Equal(t, sdk.StageStatusSuccess, status)

		// check the existence of deployment, service, virtual service
		_, err := dynamicClient.Resource(schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}).Namespace("default").Get(ctx, "traffic-test", metav1.GetOptions{})
		assert.NoError(t, err)
		_, err = dynamicClient.Resource(schema.GroupVersionResource{Group: "", Version: "v1", Resource: "services"}).Namespace("default").Get(ctx, "traffic-test", metav1.GetOptions{})
		assert.NoError(t, err)
		_, err = dynamicClient.Resource(schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}).Namespace("default").Get(ctx, "traffic-test-canary", metav1.GetOptions{})
		assert.NoError(t, err)
		verifyVirtualServiceRouting(t, dynamicClient, "traffic-test-vs-primary", []expectedRoute{
			{
				host:   "traffic-test",
				subset: "primary",
				weight: 70,
			},
			{
				host:   "traffic-test",
				subset: "canary",
				weight: 30,
			},
		})
	}

	// execute primary stage
	input := &sdk.ExecuteStageInput[kubeConfigPkg.KubernetesApplicationSpec]{
		Request: sdk.ExecuteStageRequest[kubeConfigPkg.KubernetesApplicationSpec]{
			StageName:   "K8S_PRIMARY_ROLLOUT",
			StageConfig: []byte(`{}`),
			TargetDeploymentSource: sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
				ApplicationDirectory:      filepath.Join("testdata", "primary_rollout_istio"),
				CommitHash:                "0123456789",
				ApplicationConfig:         appCfg,
				ApplicationConfigFilename: "app.pipecd.yaml",
			},
			Deployment: sdk.Deployment{
				PipedID:       "piped-id",
				ApplicationID: "app-id",
			},
		},
		Client: sdk.NewClient(nil, "kubernetes", "", "", logpersistertest.NewTestLogPersister(t), testRegistry),
		Logger: zaptest.NewLogger(t),
	}

	plugin := &Plugin{}

	status := plugin.executeK8sPrimaryRolloutStage(ctx, input, []*sdk.DeployTarget[kubeConfigPkg.KubernetesDeployTargetConfig]{
		{
			Name:   "default",
			Config: *dtConfig,
		},
	})

	assert.Equal(t, sdk.StageStatusSuccess, status)

	// check the existence of deployment, service, virtual service
	_, err := dynamicClient.Resource(schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}).Namespace("default").Get(ctx, "traffic-test", metav1.GetOptions{})
	assert.NoError(t, err)
	_, err = dynamicClient.Resource(schema.GroupVersionResource{Group: "", Version: "v1", Resource: "services"}).Namespace("default").Get(ctx, "traffic-test", metav1.GetOptions{})
	assert.NoError(t, err)
	_, err = dynamicClient.Resource(schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}).Namespace("default").Get(ctx, "traffic-test-canary", metav1.GetOptions{})
	assert.NoError(t, err)
	verifyVirtualServiceRouting(t, dynamicClient, "traffic-test-vs-primary", []expectedRoute{
		{
			host:   "traffic-test",
			subset: "primary",
			weight: 70,
		},
		{
			host:   "traffic-test",
			subset: "canary",
			weight: 30,
		},
	})
}

func TestPlugin_executeK8sPrimaryRolloutStage_withPrune(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	// initialize tool registry
	testRegistry := toolregistrytest.NewTestToolRegistry(t)

	// initialize deploy target config and dynamic client for assertions with envtest
	dtConfig, dynamicClient := setupTestDeployTargetConfigAndDynamicClient(t)

	runningOk := t.Run("prepare running state", func(t *testing.T) {
		running := filepath.Join("testdata", "primary_rollout_prune", "running")
		runningCfg := sdk.LoadApplicationConfigForTest[kubeConfigPkg.KubernetesApplicationSpec](t, filepath.Join(running, "app.pipecd.yaml"), "kubernetes")

		runningInput := &sdk.ExecuteStageInput[kubeConfigPkg.KubernetesApplicationSpec]{
			Request: sdk.ExecuteStageRequest[kubeConfigPkg.KubernetesApplicationSpec]{
				StageName:   "K8S_PRIMARY_ROLLOUT",
				StageConfig: []byte(`{"prune":true}`),
				TargetDeploymentSource: sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
					ApplicationDirectory:      running,
					CommitHash:                "0123456789",
					ApplicationConfig:         runningCfg,
					ApplicationConfigFilename: "app.pipecd.yaml",
				},
				Deployment: sdk.Deployment{
					PipedID:       "piped-id",
					ApplicationID: "app-id",
				},
			},
			Client: sdk.NewClient(nil, "kubernetes", "", "", logpersistertest.NewTestLogPersister(t), testRegistry),
			Logger: zaptest.NewLogger(t),
		}

		plugin := &Plugin{}
		status := plugin.executeK8sPrimaryRolloutStage(ctx, runningInput, []*sdk.DeployTarget[kubeConfigPkg.KubernetesDeployTargetConfig]{
			{
				Name:   "default",
				Config: *dtConfig,
			},
		})
		assert.Equal(t, sdk.StageStatusSuccess, status)

		deploymentRes := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
		_, err := dynamicClient.Resource(deploymentRes).Namespace("default").Get(ctx, "simple", metav1.GetOptions{})
		assert.NoError(t, err)
		serviceRes := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "services"}
		_, err = dynamicClient.Resource(serviceRes).Namespace("default").Get(ctx, "simple", metav1.GetOptions{})
		assert.NoError(t, err)
	})
	require.True(t, runningOk, "prepare running state subtest failed, aborting")

	t.Run("prune with target state", func(t *testing.T) {
		target := filepath.Join("testdata", "primary_rollout_prune", "target")
		targetCfg := sdk.LoadApplicationConfigForTest[kubeConfigPkg.KubernetesApplicationSpec](t, filepath.Join(target, "app.pipecd.yaml"), "kubernetes")

		running := filepath.Join("testdata", "primary_rollout_prune", "running")
		runningCfg := sdk.LoadApplicationConfigForTest[kubeConfigPkg.KubernetesApplicationSpec](t, filepath.Join(running, "app.pipecd.yaml"), "kubernetes")
		targetInput := &sdk.ExecuteStageInput[kubeConfigPkg.KubernetesApplicationSpec]{
			Request: sdk.ExecuteStageRequest[kubeConfigPkg.KubernetesApplicationSpec]{
				StageName:   "K8S_PRIMARY_ROLLOUT",
				StageConfig: []byte(`{"prune":true}`),
				RunningDeploymentSource: sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
					ApplicationDirectory:      running,
					CommitHash:                "0123456789",
					ApplicationConfig:         runningCfg,
					ApplicationConfigFilename: "app.pipecd.yaml",
				},
				TargetDeploymentSource: sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
					ApplicationDirectory:      target,
					CommitHash:                "0012345678",
					ApplicationConfig:         targetCfg,
					ApplicationConfigFilename: "app.pipecd.yaml",
				},
				Deployment: sdk.Deployment{
					PipedID:       "piped-id",
					ApplicationID: "app-id",
				},
			},
			Client: sdk.NewClient(nil, "kubernetes", "", "", logpersistertest.NewTestLogPersister(t), testRegistry),
			Logger: zaptest.NewLogger(t),
		}

		plugin := &Plugin{}
		status := plugin.executeK8sPrimaryRolloutStage(ctx, targetInput, []*sdk.DeployTarget[kubeConfigPkg.KubernetesDeployTargetConfig]{
			{
				Name:   "default",
				Config: *dtConfig,
			},
		})
		assert.Equal(t, sdk.StageStatusSuccess, status)

		deploymentRes := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
		_, err := dynamicClient.Resource(deploymentRes).Namespace("default").Get(ctx, "simple", metav1.GetOptions{})
		assert.NoError(t, err)
		serviceRes := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "services"}
		_, err = dynamicClient.Resource(serviceRes).Namespace("default").Get(ctx, "simple", metav1.GetOptions{})
		assert.Error(t, err)
		require.Truef(t, apierrors.IsNotFound(err), "expected error to be NotFound, but got %v", err)
	})
}

func TestPlugin_executeK8sPrimaryRolloutStage_withIstioAndPrune(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	// initialize tool registry
	testRegistry := toolregistrytest.NewTestToolRegistry(t)

	// initialize deploy target config and dynamic client for assertions with envtest
	dtConfig, dynamicClient := setupTestDeployTargetConfigAndDynamicClient(t)
	deployTargets := []*sdk.DeployTarget[kubeConfigPkg.KubernetesDeployTargetConfig]{
		{
			Name:   "default",
			Config: *dtConfig,
		},
	}

	// install istio
	installIstioCRDs(t, dtConfig)

	newInput := func(stageName, stageConfig string, source sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]) *sdk.ExecuteStageInput[kubeConfigPkg.KubernetesApplicationSpec] {
		return &sdk.ExecuteStageInput[kubeConfigPkg.KubernetesApplicationSpec]{
			Request: sdk.ExecuteStageRequest[kubeConfigPkg.KubernetesApplicationSpec]{
				StageName:              stageName,
				StageConfig:            []byte(stageConfig),
				TargetDeploymentSource: source,
				Deployment: sdk.Deployment{
					PipedID:       "piped-id",
					ApplicationID: "app-id",
				},
			},
			Client: sdk.NewClient(nil, "kubernetes", "", "", logpersistertest.NewTestLogPersister(t), testRegistry),
			Logger: zaptest.NewLogger(t),
		}
	}

	target := filepath.Join("testdata", "primary_rollout_istio")
	targetCfg := sdk.LoadApplicationConfigForTest[kubeConfigPkg.KubernetesApplicationSpec](t, filepath.Join(target, "app.pipecd.yaml"), "kubernetes")

	// The running commit has one more manifest, which must be pruned.
	running := t.TempDir()
	require.NoError(t, os.CopyFS(running, os.DirFS(target)))
	require.NoError(t, os.WriteFile(filepath.Join(running, "configmap.yaml"), []byte(`
apiVersion: v1
kind: ConfigMap
metadata:
  name: removed-from-git
`), 0o600))
	runningCfg := sdk.LoadApplicationConfigForTest[kubeConfigPkg.KubernetesApplicationSpec](t, filepath.Join(running, "app.pipecd.yaml"), "kubernetes")
	runningCfg.Spec.Input.Manifests = append(runningCfg.Spec.Input.Manifests, "configmap.yaml")

	plugin := &Plugin{}

	// K8S_SYNC adds the label of the primary variant to all manifests, including the VirtualService.
	status := plugin.executeK8sSyncStage(ctx, newInput("K8S_SYNC", ``, sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
		ApplicationDirectory:      running,
		CommitHash:                "0123456789",
		ApplicationConfig:         runningCfg,
		ApplicationConfigFilename: "app.pipecd.yaml",
	}), deployTargets)
	require.Equal(t, sdk.StageStatusSuccess, status)

	configMapRes := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}
	_, err := dynamicClient.Resource(configMapRes).Namespace("default").Get(ctx, "removed-from-git", metav1.GetOptions{})
	require.NoError(t, err)

	status = plugin.executeK8sPrimaryRolloutStage(ctx, newInput("K8S_PRIMARY_ROLLOUT", `{"prune":true}`, sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
		ApplicationDirectory:      target,
		CommitHash:                "0012345678",
		ApplicationConfig:         targetCfg,
		ApplicationConfigFilename: "app.pipecd.yaml",
	}), deployTargets)
	require.Equal(t, sdk.StageStatusSuccess, status)

	// The VirtualService is still defined in Git, although the stage doesn't apply it.
	verifyVirtualServiceRouting(t, dynamicClient, "traffic-test-vs-primary", []expectedRoute{
		{
			host:   "traffic-test",
			subset: "primary",
			weight: 100,
		},
	})

	_, err = dynamicClient.Resource(configMapRes).Namespace("default").Get(ctx, "removed-from-git", metav1.GetOptions{})
	require.Truef(t, apierrors.IsNotFound(err), "expected error to be NotFound, but got %v", err)
}

func TestPlugin_executeK8sPrimaryRolloutStage_withIstioNoVirtualService(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	testRegistry := toolregistrytest.NewTestToolRegistry(t)
	dtConfig, dynamicClient := setupTestDeployTargetConfigAndDynamicClient(t)

	deploymentRes := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	serviceRes := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "services"}
	configMapRes := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}

	runningDir := filepath.Join("testdata", "primary_rollout_istio")
	runningCfg := sdk.LoadApplicationConfigForTest[kubeConfigPkg.KubernetesApplicationSpec](t, filepath.Join(runningDir, "app.pipecd.yaml"), "kubernetes")

	runningInput := &sdk.ExecuteStageInput[kubeConfigPkg.KubernetesApplicationSpec]{
		Request: sdk.ExecuteStageRequest[kubeConfigPkg.KubernetesApplicationSpec]{
			StageName:   "K8S_PRIMARY_ROLLOUT",
			StageConfig: []byte(`{}`),
			TargetDeploymentSource: sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
				ApplicationDirectory:      runningDir,
				CommitHash:                "0123456789",
				ApplicationConfig:         runningCfg,
				ApplicationConfigFilename: "app.pipecd.yaml",
			},
			Deployment: sdk.Deployment{
				PipedID:       "piped-id",
				ApplicationID: "app-id",
			},
		},
		Client: sdk.NewClient(nil, "kubernetes", "", "", logpersistertest.NewTestLogPersister(t), testRegistry),
		Logger: zaptest.NewLogger(t),
	}

	plugin := &Plugin{}
	deployTargets := []*sdk.DeployTarget[kubeConfigPkg.KubernetesDeployTargetConfig]{
		{
			Name:   "default",
			Config: *dtConfig,
		},
	}

	status := plugin.executeK8sPrimaryRolloutStage(ctx, runningInput, deployTargets)
	require.Equal(t, sdk.StageStatusSuccess, status)

	_, err := dynamicClient.Resource(deploymentRes).Namespace("default").Get(ctx, "traffic-test", metav1.GetOptions{})
	require.NoError(t, err)
	_, err = dynamicClient.Resource(serviceRes).Namespace("default").Get(ctx, "traffic-test", metav1.GetOptions{})
	require.NoError(t, err)

	targetDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(targetDir, "app.pipecd.yaml"), []byte(`apiVersion: pipecd.dev/v1beta1
kind: Application
spec:
  name: primary-rollout-istio-test
  plugins:
    kubernetes:
      input:
        manifests:
          - deployment.yaml
          - service.yaml
          - configmap.yaml
        kubectlVersion: 1.32.2
      service:
        name: traffic-test
      trafficRouting:
        method: istio
        istio:
          virtualService:
            name: traffic-test-vs-primary
  pipeline:
    stages:
      - name: K8S_PRIMARY_ROLLOUT
        with:
          prune: true
`), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(targetDir, "deployment.yaml"), []byte(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: traffic-test
spec:
  replicas: 3
  selector:
    matchLabels:
      app: traffic-test
  template:
    metadata:
      labels:
        app: traffic-test
        pipecd.dev/variant: primary
    spec:
      containers:
      - name: traffic-test
        image: nginx:1.25
        ports:
        - containerPort: 80
`), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(targetDir, "service.yaml"), []byte(`apiVersion: v1
kind: Service
metadata:
  name: traffic-test
spec:
  selector:
    app: traffic-test
  ports:
  - port: 80
    targetPort: 80
  type: ClusterIP
`), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(targetDir, "configmap.yaml"), []byte(`apiVersion: v1
kind: ConfigMap
metadata:
  name: traffic-test-cm
data:
  key: value
`), 0600))

	targetCfg := sdk.LoadApplicationConfigForTest[kubeConfigPkg.KubernetesApplicationSpec](t, filepath.Join(targetDir, "app.pipecd.yaml"), "kubernetes")
	targetInput := &sdk.ExecuteStageInput[kubeConfigPkg.KubernetesApplicationSpec]{
		Request: sdk.ExecuteStageRequest[kubeConfigPkg.KubernetesApplicationSpec]{
			StageName:   "K8S_PRIMARY_ROLLOUT",
			StageConfig: []byte(`{"prune":true}`),
			RunningDeploymentSource: sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
				ApplicationDirectory:      runningDir,
				CommitHash:                "0123456789",
				ApplicationConfig:         runningCfg,
				ApplicationConfigFilename: "app.pipecd.yaml",
			},
			TargetDeploymentSource: sdk.DeploymentSource[kubeConfigPkg.KubernetesApplicationSpec]{
				ApplicationDirectory:      targetDir,
				CommitHash:                "0012345678",
				ApplicationConfig:         targetCfg,
				ApplicationConfigFilename: "app.pipecd.yaml",
			},
			Deployment: sdk.Deployment{
				PipedID:       "piped-id",
				ApplicationID: "app-id",
			},
		},
		Client: sdk.NewClient(nil, "kubernetes", "", "", logpersistertest.NewTestLogPersister(t), testRegistry),
		Logger: zaptest.NewLogger(t),
	}

	status = plugin.executeK8sPrimaryRolloutStage(ctx, targetInput, deployTargets)
	assert.Equal(t, sdk.StageStatusFailure, status)

	// Verify target manifests were not applied.
	_, err = dynamicClient.Resource(configMapRes).Namespace("default").Get(ctx, "traffic-test-cm", metav1.GetOptions{})
	require.Error(t, err)
	assert.Truef(t, apierrors.IsNotFound(err), "expected ConfigMap not to be created, but got %v", err)

	// Verify live primary resources were not deleted/pruned or updated.
	liveDeploymentObj, err := dynamicClient.Resource(deploymentRes).Namespace("default").Get(ctx, "traffic-test", metav1.GetOptions{})
	require.NoError(t, err)
	var liveDeployment appsv1.Deployment
	require.NoError(t, runtime.DefaultUnstructuredConverter.FromUnstructured(liveDeploymentObj.Object, &liveDeployment))
	require.Len(t, liveDeployment.Spec.Template.Spec.Containers, 1)
	assert.Equal(t, "nginx:1.22", liveDeployment.Spec.Template.Spec.Containers[0].Image)

	_, err = dynamicClient.Resource(serviceRes).Namespace("default").Get(ctx, "traffic-test", metav1.GetOptions{})
	require.NoError(t, err)
}

func TestGeneratePrimaryManifests(t *testing.T) {
	t.Parallel()

	appCfg := &kubeConfigPkg.KubernetesApplicationSpec{
		Service: kubeConfigPkg.K8sResourceReference{
			Kind: "Service",
			Name: "my-service",
		},
	}

	const variantLabel = "pipecd.dev/variant"
	const variant = "primary"

	testcases := []struct {
		name       string
		inputYAML  string
		stageCfg   kubeConfigPkg.K8sPrimaryRolloutStageOptions
		expectYAML string
		expectErr  bool
	}{
		{
			name: "add variant label to selector",
			inputYAML: `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
spec:
  selector:
    matchLabels:
      app: simple
  template:
    metadata:
      labels:
        app: simple
`,
			stageCfg: kubeConfigPkg.K8sPrimaryRolloutStageOptions{
				AddVariantLabelToSelector: true,
			},
			expectYAML: `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
spec:
  selector:
    matchLabels:
      app: simple
      pipecd.dev/variant: primary
  template:
    metadata:
      labels:
        app: simple
        pipecd.dev/variant: primary
`,
		},
		{
			name: "create service with suffix",
			inputYAML: `
apiVersion: v1
kind: Service
metadata:
  name: my-service
spec:
  selector:
    app: my-app
  type: NodePort
  ports:
    - port: 80
      targetPort: 8080
`,
			stageCfg: kubeConfigPkg.K8sPrimaryRolloutStageOptions{
				CreateService: true,
				Suffix:        "custom",
			},
			expectYAML: `
apiVersion: v1
kind: Service
metadata:
  name: my-service
spec:
  selector:
    app: my-app
  type: NodePort
  ports:
    - port: 80
      targetPort: 8080
---
apiVersion: v1
kind: Service
metadata:
  name: my-service-custom
  annotations:
    pipecd.dev/resource-key: :Service::my-service-custom
spec:
  selector:
    app: my-app
    pipecd.dev/variant: primary
  type: ClusterIP
  ports:
    - port: 80
      targetPort: 8080
`,
		},
		{
			name: "error when service is not matched with config",
			inputYAML: `
apiVersion: v1
kind: Service
metadata:
  name: other-service
spec:
  selector:
    app: my-app
  type: NodePort
  ports:
    - port: 80
      targetPort: 8080
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
spec:
  selector:
    matchLabels:
      app: simple
  template:
    metadata:
      labels:
        app: simple
`,
			stageCfg: kubeConfigPkg.K8sPrimaryRolloutStageOptions{
				CreateService: true,
			},
			expectErr: true,
		},
		{
			name: "error when no service found for CreateService",
			inputYAML: `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: simple
spec:
  selector:
    matchLabels:
      app: simple
  template:
    metadata:
      labels:
        app: simple
`,
			stageCfg: kubeConfigPkg.K8sPrimaryRolloutStageOptions{
				CreateService: true,
			},
			expectErr: true,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			manifests, err := provider.ParseManifests(tc.inputYAML)
			require.NoError(t, err)

			result, err := generatePrimaryManifests(appCfg, manifests, tc.stageCfg, variantLabel, variant)
			if tc.expectErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)

			expects, err := provider.ParseManifests(tc.expectYAML)
			require.NoError(t, err)
			require.Equal(t, len(expects), len(result))

			for i := range expects {
				// Compare manifests by converting to structured objects.
				switch expects[i].Kind() {
				case "Deployment":
					var want, got appsv1.Deployment
					err := expects[i].ConvertToStructuredObject(&want)
					require.NoError(t, err)
					err = result[i].ConvertToStructuredObject(&got)
					require.NoError(t, err)
					assert.Equal(t, want, got)
				case "Service":
					var want, got corev1.Service
					err := expects[i].ConvertToStructuredObject(&want)
					require.NoError(t, err)
					err = result[i].ConvertToStructuredObject(&got)
					require.NoError(t, err)
					assert.Equal(t, want, got)
				}
			}
		})
	}
}

func TestGeneratePrimaryManifestsUsesConfiguredWorkloads(t *testing.T) {
	t.Parallel()

	const variantLabel = "pipecd.dev/variant"
	manifests, err := provider.ParseManifests(`
apiVersion: apps/v1
kind: Deployment
metadata:
  name: helper
spec:
  selector:
    matchLabels:
      app: helper
  template:
    metadata:
      labels:
        app: helper
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: primary
spec:
  selector:
    matchLabels:
      app: primary
  template:
    metadata:
      labels:
        app: primary
`)
	require.NoError(t, err)

	appCfg := &kubeConfigPkg.KubernetesApplicationSpec{
		Workloads: []kubeConfigPkg.K8sResourceReference{
			{Kind: "StatefulSet", Name: "primary"},
		},
	}
	got, err := generatePrimaryManifests(appCfg, manifests, kubeConfigPkg.K8sPrimaryRolloutStageOptions{
		AddVariantLabelToSelector: true,
	}, variantLabel, "primary")
	require.NoError(t, err)
	require.Len(t, got, 2)

	for _, path := range [][]string{
		{"spec", "selector", "matchLabels", variantLabel},
		{"spec", "template", "metadata", "labels", variantLabel},
	} {
		value, found, err := got[0].NestedString(path...)
		require.NoError(t, err)
		assert.False(t, found, "excluded Deployment gained variant label at %v: %q", path, value)

		value, found, err = got[1].NestedString(path...)
		require.NoError(t, err)
		assert.True(t, found, "configured StatefulSet lacks variant label at %v", path)
		assert.Equal(t, "primary", value)
	}
}
