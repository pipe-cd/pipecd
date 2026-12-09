// Copyright 2024 The PipeCD Authors.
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

package model

import (
	"fmt"
	"slices"
)

// enumNames returns the names of the given enum in enum-number order. Iterating
// the generated maps directly gives a random order on every run, which made the
// value lists in the CLI help output change between runs.
func enumNames(names map[int32]string) []string {
	numbers := make([]int32, 0, len(names))
	for number := range names {
		numbers = append(numbers, number)
	}
	slices.Sort(numbers)

	out := make([]string, 0, len(numbers))
	for _, number := range numbers {
		out = append(out, names[number])
	}
	return out
}

// ApplicationKindStrings returns a list of available deployment kinds in string.
func ApplicationKindStrings() []string {
	return enumNames(ApplicationKind_name)
}

func (ak ApplicationKind) ToRollbackKind() RollbackKind {
	switch ak {
	case ApplicationKind_KUBERNETES:
		return RollbackKind_Rollback_KUBERNETES
	case ApplicationKind_TERRAFORM:
		return RollbackKind_Rollback_TERRAFORM
	case ApplicationKind_LAMBDA:
		return RollbackKind_Rollback_LAMBDA
	case ApplicationKind_CLOUDRUN:
		return RollbackKind_Rollback_CLOUDRUN
	case ApplicationKind_ECS:
		return RollbackKind_Rollback_ECS
	default:
		return RollbackKind_Rollback_KUBERNETES
	}
}

// ContainLabels checks if it has all the given labels.
func (a *ApplicationInfo) ContainLabels(labels map[string]string) bool {
	if len(a.Labels) < len(labels) {
		return false
	}

	for k, v := range labels {
		value, ok := a.Labels[k]
		if !ok {
			return false
		}
		if value != v {
			return false
		}
	}
	return true
}

// SyncStrategyFromString converts a string to SyncStrategy.
func SyncStrategyFromString(s string) (SyncStrategy, error) {
	strategy, ok := SyncStrategy_value[s]
	if !ok {
		return SyncStrategy_AUTO, fmt.Errorf("invalid sync strategy %s", s)
	}
	return SyncStrategy(strategy), nil
}

// SyncStrategyStrings returns a list of available sync strategies in string.
func SyncStrategyStrings() []string {
	return enumNames(SyncStrategy_name)
}
