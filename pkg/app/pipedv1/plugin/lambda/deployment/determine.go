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
	"fmt"
	"strings"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/lambda/provider"
)

func determineVersions(fm provider.FunctionManifest) ([]sdk.ArtifactVersion, error) {
	return provider.FindArtifactVersions(fm)
}

func determineStrategy(running, target provider.FunctionManifest) *sdk.DetermineStrategyResponse {
	var changes []string

	if running.Spec.ImageURI != target.Spec.ImageURI {
		changes = append(changes, describeImageChange(running.Spec.ImageURI, target.Spec.ImageURI))
	}

	if running.Spec.S3Bucket != target.Spec.S3Bucket ||
		running.Spec.S3Key != target.Spec.S3Key ||
		running.Spec.S3ObjectVersion != target.Spec.S3ObjectVersion {
		changes = append(changes, fmt.Sprintf("S3 artifact s3://%s/%s (%s -> %s)",
			target.Spec.S3Bucket, target.Spec.S3Key, running.Spec.S3ObjectVersion, target.Spec.S3ObjectVersion))
	}

	if running.Spec.SourceCode != target.Spec.SourceCode {
		changes = append(changes, fmt.Sprintf("source ref from %q to %q",
			running.Spec.SourceCode.Ref, target.Spec.SourceCode.Ref))
	}

	if len(changes) > 0 {
		return &sdk.DetermineStrategyResponse{
			Strategy: sdk.SyncStrategyPipelineSync,
			Summary:  fmt.Sprintf("Sync progressively because of updating %s", strings.Join(changes, ", ")),
		}
	}

	return &sdk.DetermineStrategyResponse{
		Strategy: sdk.SyncStrategyQuickSync,
		Summary:  "Quick sync because no function artifact change was detected",
	}
}

func describeImageChange(runningImage, targetImage string) string {
	rName, rTag, rDigest := provider.ParseContainerImage(runningImage)
	tName, tTag, tDigest := provider.ParseContainerImage(targetImage)
	rVer := rDigest
	if rVer == "" {
		rVer = rTag
	}
	tVer := tDigest
	if tVer == "" {
		tVer = tTag
	}
	if rName != "" && rName == tName && rVer != tVer {
		return fmt.Sprintf("image %s from %s to %s", rName, rVer, tVer)
	}
	return fmt.Sprintf("image from %s to %s", runningImage, targetImage)
}
