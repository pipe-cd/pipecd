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

package executestage

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/pipe-cd/piped-plugin-sdk-go/unit"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/analysis/analysisprovider/metrics/prometheus"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/analysis/config"
)

// newHangingServer returns a server that never answers a request. The returned
// channel gets a value when a request arrives.
func newHangingServer(t *testing.T) (*httptest.Server, <-chan struct{}) {
	t.Helper()

	started := make(chan struct{}, 10)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		started <- struct{}{}
		<-release
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})
	return server, started
}

// Skipping the stage cancels the context while a query may still be running.
func TestAnalyzers_StageEndsDuringQuery(t *testing.T) {
	t.Parallel()

	const interval = 10 * time.Millisecond
	analyzers := map[string]func(t *testing.T, url string) func(context.Context) error{
		"http": func(t *testing.T, url string) func(context.Context) error {
			e := &executor{logger: zap.NewNop(), logPersister: &fakeLogPersister{}}
			a, err := e.newAnalyzerForHTTP(0, &config.TemplatableAnalysisHTTP{
				AnalysisHTTP: config.AnalysisHTTP{
					URL:          url,
					Method:       http.MethodGet,
					ExpectedCode: http.StatusOK,
					Interval:     unit.Duration(interval),
				},
			}, &config.AnalysisTemplateSpec{})
			require.NoError(t, err)
			return a.run
		},
		"metrics": func(t *testing.T, url string) func(context.Context) error {
			provider, err := prometheus.NewProvider(url)
			require.NoError(t, err)
			maxValue := 1.0
			a := newMetricsAnalyzer("metrics-0", config.AnalysisMetrics{
				Strategy: config.AnalysisStrategyThreshold,
				Query:    "up",
				Expected: config.AnalysisExpected{Max: &maxValue},
				Interval: unit.Duration(interval),
			}, time.Now(), provider, nil, argsTemplate{}, zap.NewNop(), &fakeLogPersister{})
			return a.run
		},
	}

	for name, newRun := range analyzers {
		t.Run(name+" analysis is skipped", func(t *testing.T) {
			t.Parallel()
			server, started := newHangingServer(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go func() {
				<-started
				cancel()
			}()
			assert.NoError(t, newRun(t, server.URL)(ctx))
		})
		t.Run(name+" analysis reaches its duration", func(t *testing.T) {
			t.Parallel()
			server, _ := newHangingServer(t)
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			assert.NoError(t, newRun(t, server.URL)(ctx))
		})
	}
}

func TestAnalyzer_FailedQueries(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name string
		err  error
	}{
		{
			name: "query failed",
			err:  errors.New("unexpected status code 500"),
		},
		{
			name: "query timed out before the stage ends",
			err:  context.DeadlineExceeded,
		},
		{
			name: "query was cancelled before the stage ends",
			err:  context.Canceled,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			evaluate := func(context.Context, string) (bool, string, error) {
				calls++
				return false, "", tc.err
			}
			a := newAnalyzer("http-0", "HTTP", "", evaluate, time.Millisecond, 1, false, zap.NewNop(), &fakeLogPersister{})
			assert.Error(t, a.run(context.Background()))
			assert.Equal(t, 2, calls)
		})
	}
}
