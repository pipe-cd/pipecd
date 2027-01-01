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

package livestate

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	ecsconfig "github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/ecs/config"
)

func newGetLivestateInput(t *testing.T) *sdk.GetLivestateInput[ecsconfig.ECSApplicationSpec] {
	t.Helper()

	appDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(appDir, "servicedef.yaml"), []byte("cluster: cluster\nserviceName: web\n"), 0o600))

	return &sdk.GetLivestateInput[ecsconfig.ECSApplicationSpec]{
		Request: sdk.GetLivestateRequest[ecsconfig.ECSApplicationSpec]{
			ApplicationID: "app-id",
			DeploymentSource: sdk.DeploymentSource[ecsconfig.ECSApplicationSpec]{
				ApplicationDirectory: appDir,
				ApplicationConfig: &sdk.ApplicationConfig[ecsconfig.ECSApplicationSpec]{
					Spec: &ecsconfig.ECSApplicationSpec{
						Input: ecsconfig.ECSDeploymentInput{ServiceDefinitionFile: "servicedef.yaml"},
					},
				},
			},
		},
		Logger: zaptest.NewLogger(t),
	}
}

func TestGetLivestate_UsesDeployTargetOfApplication(t *testing.T) {
	// The credential scope of the request signature has the region that the client was created for.
	region := regexp.MustCompile(`Credential=[^/]+/[0-9]+/([^/]+)/ecs/`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := region.FindStringSubmatch(r.Header.Get("Authorization"))
		if m == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		if strings.HasSuffix(r.Header.Get("X-Amz-Target"), ".DescribeServices") {
			fmt.Fprintf(w, `{"services": [{"serviceArn": "arn:aws:ecs:%s:111111111111:service/cluster/web", "serviceName": "web", "status": "ACTIVE"}]}`, m[1])
			return
		}
		fmt.Fprint(w, "{}")
	}))
	defer server.Close()

	t.Setenv("AWS_ENDPOINT_URL_ECS", server.URL)
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")

	// One plugin serves the applications of all its deploy targets.
	// The registry caches the clients by name for the whole process, so the names have the address of
	// this test's server. Otherwise "go test -count=2" would get clients for a server that is closed.
	plugin := &ECSLivestatePlugin{}
	dev := &sdk.DeployTarget[ecsconfig.ECSDeployTargetConfig]{
		Name:   "dev-" + server.URL,
		Config: ecsconfig.ECSDeployTargetConfig{Region: "us-east-1"},
	}
	prod := &sdk.DeployTarget[ecsconfig.ECSDeployTargetConfig]{
		Name:   "prod-" + server.URL,
		Config: ecsconfig.ECSDeployTargetConfig{Region: "us-west-2"},
	}

	for _, dt := range []*sdk.DeployTarget[ecsconfig.ECSDeployTargetConfig]{dev, prod, dev} {
		got, err := plugin.GetLivestate(t.Context(), nil, []*sdk.DeployTarget[ecsconfig.ECSDeployTargetConfig]{dt}, newGetLivestateInput(t))
		require.NoError(t, err)
		require.Len(t, got.LiveState.Resources, 1)
		assert.Equal(t, fmt.Sprintf("arn:aws:ecs:%s:111111111111:service/cluster/web", dt.Config.Region), got.LiveState.Resources[0].ID)
		assert.Equal(t, dt.Name, got.LiveState.Resources[0].DeployTarget)
	}
}

func TestGetLivestate_RequiresOneDeployTarget(t *testing.T) {
	t.Parallel()

	dt := &sdk.DeployTarget[ecsconfig.ECSDeployTargetConfig]{Name: "dev"}

	for _, deployTargets := range [][]*sdk.DeployTarget[ecsconfig.ECSDeployTargetConfig]{nil, {dt, dt}} {
		t.Run(fmt.Sprintf("%d deploy targets", len(deployTargets)), func(t *testing.T) {
			t.Parallel()

			_, err := (&ECSLivestatePlugin{}).GetLivestate(t.Context(), nil, deployTargets, newGetLivestateInput(t))
			assert.EqualError(t, err, fmt.Sprintf("only 1 deploy target is allowed but got %d", len(deployTargets)))
		})
	}
}
