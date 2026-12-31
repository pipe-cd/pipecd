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
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// IsPipeCDManagedTaskSet checks if the given TaskSet is managed by PipeCD ECS Plugin by looking for specific tags.
func IsPipeCDManagedTaskSet(ts *types.TaskSet) bool {
	if ts == nil {
		return false
	}
	for _, tag := range ts.Tags {
		if aws.ToString(tag.Key) == LabelManagedBy && aws.ToString(tag.Value) == ManagedByECSPlugin {
			return true
		}
	}
	return false
}
