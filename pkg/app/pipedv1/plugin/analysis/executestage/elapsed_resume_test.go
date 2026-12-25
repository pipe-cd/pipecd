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
	"iter"
	"testing"
	"time"

	sdk "github.com/pipe-cd/piped-plugin-sdk-go"
	"github.com/pipe-cd/piped-plugin-sdk-go/logpersister/logpersistertest"
	"github.com/pipe-cd/piped-plugin-sdk-go/unit"
	"go.uber.org/zap"

	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/analysis/analysisresultstore"
	"github.com/pipe-cd/pipecd/pkg/app/pipedv1/plugin/analysis/config"
)

func TestExecutePersistsElapsedTimeAfterCancellation(t *testing.T) {
	client := &fakeStageClient{metadata: map[string]string{}}
	logger := zap.NewNop()
	stage := &config.AnalysisStageOptions{Duration: unit.Duration(time.Hour)}

	parent, cancel := context.WithCancel(context.Background())
	cancel()
	first := &executor{
		stageConfig:         stage,
		analysisResultStore: nopAnalysisStore{},
		sharedConfigDir:     t.TempDir(),
		logger:              logger,
		logPersister:        logpersistertest.NewTestLogPersister(t),
		client:              client,
	}
	first.execute(parent)
	if client.putCtxErr != nil {
		t.Fatalf("elapsed time was stored with a cancelled context: %v", client.putCtxErr)
	}
	saved := client.metadata[elapsedTimeKey]
	if saved == "" {
		t.Fatal("elapsed time was not stored")
	}
	want, err := time.ParseDuration(saved)
	if err != nil {
		t.Fatalf("stored elapsed time %q: %v", saved, err)
	}

	second := &executor{
		stageConfig:         stage,
		analysisResultStore: nopAnalysisStore{},
		sharedConfigDir:     t.TempDir(),
		logger:              logger,
		logPersister:        logpersistertest.NewTestLogPersister(t),
		client:              client,
	}
	if got := second.execute(context.Background()); got != sdk.StageStatusSuccess {
		t.Fatalf("resumed analysis status = %s", got)
	}
	if second.previousElapsedTime != want {
		t.Fatalf("resumed elapsed time = %s, want %s", second.previousElapsedTime, want)
	}
}

type fakeStageClient struct {
	metadata  map[string]string
	putCtxErr error
}

func (f *fakeStageClient) GetStageMetadata(_ context.Context, key string) (string, bool, error) {
	value, ok := f.metadata[key]
	return value, ok, nil
}

func (f *fakeStageClient) PutStageMetadata(_ context.Context, key, value string) error {
	f.metadata[key] = value
	return nil
}

func (f *fakeStageClient) PutStageMetadataMulti(ctx context.Context, metadata map[string]string) error {
	f.putCtxErr = ctx.Err()
	for key, value := range metadata {
		f.metadata[key] = value
	}
	return nil
}

func (f *fakeStageClient) ListStageCommands(context.Context, ...sdk.CommandType) iter.Seq2[*sdk.StageCommand, error] {
	return func(yield func(*sdk.StageCommand, error) bool) {}
}

type nopAnalysisStore struct{}

func (nopAnalysisStore) GetLatestAnalysisResult(context.Context) (*analysisresultstore.AnalysisResult, error) {
	return nil, analysisresultstore.ErrNotFound
}

func (nopAnalysisStore) PutLatestAnalysisResult(context.Context, *analysisresultstore.AnalysisResult) error {
	return nil
}
