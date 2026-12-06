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
	"testing"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/stretchr/testify/assert"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/provider"
)

func TestDetermineStrategy(t *testing.T) {
	t.Parallel()

	base := provider.FunctionManifest{
		Spec: provider.FunctionManifestSpec{
			Name:     "my-fn",
			ImageURI: "123.dkr.ecr.us-east-1.amazonaws.com/my-fn:v1",
			Memory:   256,
			Timeout:  10,
		},
	}

	t.Run("container image changed uses PipelineSync", func(t *testing.T) {
		target := base
		target.Spec.ImageURI = "123.dkr.ecr.us-east-1.amazonaws.com/my-fn:v2"
		got := determineStrategy(base, target)
		assert.Equal(t, sdk.SyncStrategyPipelineSync, got.Strategy)
		assert.Contains(t, got.Summary, "v1 to v2")
	})

	t.Run("s3 object version changed uses PipelineSync", func(t *testing.T) {
		r := provider.FunctionManifest{
			Spec: provider.FunctionManifestSpec{
				Name:            "my-fn",
				S3Bucket:        "b",
				S3Key:           "app.zip",
				S3ObjectVersion: "v1",
			},
		}
		tgt := r
		tgt.Spec.S3ObjectVersion = "v2"
		got := determineStrategy(r, tgt)
		assert.Equal(t, sdk.SyncStrategyPipelineSync, got.Strategy)
	})

	t.Run("source ref changed uses PipelineSync", func(t *testing.T) {
		r := provider.FunctionManifest{
			Spec: provider.FunctionManifestSpec{
				Name:       "my-fn",
				SourceCode: provider.SourceCode{Git: "https://github.com/org/repo.git", Ref: "aaa"},
			},
		}
		tgt := r
		tgt.Spec.SourceCode.Ref = "bbb"
		got := determineStrategy(r, tgt)
		assert.Equal(t, sdk.SyncStrategyPipelineSync, got.Strategy)
	})

	t.Run("memory only changed uses QuickSync", func(t *testing.T) {
		target := base
		target.Spec.Memory = 512
		got := determineStrategy(base, target)
		assert.Equal(t, sdk.SyncStrategyQuickSync, got.Strategy)
	})
}
