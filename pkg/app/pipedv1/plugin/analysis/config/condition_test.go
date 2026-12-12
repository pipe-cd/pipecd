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

package config

import (
	"testing"
	"time"

	unit "github.com/pipe-cd/piped-plugin-sdk-go/unit"
	"github.com/stretchr/testify/assert"
)

func floatPointer(v float64) *float64 {
	return &v
}

func TestAnalysisExpectedString(t *testing.T) {
	testcases := []struct {
		name string
		Min  *float64
		Max  *float64
		want string
	}{
		{
			name: "only min given",
			Min:  floatPointer(1.5),
			want: "1.5 <=",
		},
		{
			name: "only max given",
			Max:  floatPointer(1.5),
			want: "<= 1.5",
		},
		{
			name: "both min and max given",
			Min:  floatPointer(1.5),
			Max:  floatPointer(2.5),
			want: "1.5 <= 2.5",
		},
		{
			name: "invalid range",
			want: "",
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			e := &AnalysisExpected{
				Min: tc.Min,
				Max: tc.Max,
			}
			got := e.String()
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestAnalysisExpectedValidate(t *testing.T) {
	testcases := []struct {
		name    string
		Min     *float64
		Max     *float64
		wantErr bool
	}{
		{
			name:    "neither min nor max given",
			wantErr: true,
		},
		{
			name:    "only min given",
			Min:     floatPointer(1.5),
			wantErr: false,
		},
		{
			name:    "only max given",
			Max:     floatPointer(1.5),
			wantErr: false,
		},
		{
			name:    "min less than max",
			Min:     floatPointer(1.5),
			Max:     floatPointer(2.5),
			wantErr: false,
		},
		{
			name:    "min equal to max",
			Min:     floatPointer(1.5),
			Max:     floatPointer(1.5),
			wantErr: false,
		},
		{
			name:    "min greater than max",
			Min:     floatPointer(2.5),
			Max:     floatPointer(1.5),
			wantErr: true,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			e := &AnalysisExpected{
				Min: tc.Min,
				Max: tc.Max,
			}
			err := e.Validate()
			assert.Equal(t, tc.wantErr, err != nil)
		})
	}
}

func TestAnalysisMetricsValidate(t *testing.T) {
	testcases := []struct {
		name     string
		strategy string
		expected AnalysisExpected
		wantErr  bool
	}{
		{
			name:     "threshold with a valid range",
			strategy: AnalysisStrategyThreshold,
			expected: AnalysisExpected{Min: floatPointer(1), Max: floatPointer(2)},
			wantErr:  false,
		},
		{
			name:     "threshold without expected",
			strategy: AnalysisStrategyThreshold,
			wantErr:  true,
		},
		{
			name:     "threshold with min greater than max",
			strategy: AnalysisStrategyThreshold,
			expected: AnalysisExpected{Min: floatPointer(10), Max: floatPointer(5)},
			wantErr:  true,
		},
		{
			name:     "previous strategy does not need expected",
			strategy: AnalysisStrategyPrevious,
			wantErr:  false,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			m := &AnalysisMetrics{
				Strategy:  tc.strategy,
				Provider:  "provider",
				Query:     "query",
				Interval:  unit.Duration(time.Minute),
				Deviation: AnalysisDeviationEither,
				Expected:  tc.expected,
			}
			err := m.Validate()
			assert.Equal(t, tc.wantErr, err != nil)
		})
	}
}
