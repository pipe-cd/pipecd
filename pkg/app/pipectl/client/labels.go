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

package client

import (
	"fmt"
	"strings"
)

// ParseLabels parses label filters given in the form KEY:VALUE.
// It returns an error for a value without a colon or with an empty key,
// so a malformed filter is not silently dropped.
func ParseLabels(labels []string) (map[string]string, error) {
	parsed := make(map[string]string, len(labels))
	for _, label := range labels {
		key, value, ok := strings.Cut(label, ":")
		if !ok || key == "" {
			return nil, fmt.Errorf("invalid label %q: expected KEY:VALUE", label)
		}
		parsed[key] = value
	}
	return parsed, nil
}
