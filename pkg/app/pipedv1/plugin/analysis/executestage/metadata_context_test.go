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
	"testing"
	"time"

	"go.uber.org/zap"
)

func TestMetadataSaveContextSurvivesStageCancellation(t *testing.T) {
	t.Parallel()
	parent, cancelParent := context.WithCancel(context.Background())
	cancelParent()

	saveCtx, cancel := metadataSaveContext(parent)
	defer cancel()

	if err := saveCtx.Err(); err != nil {
		t.Fatalf("save context error = %v, want nil after the stage context is cancelled", err)
	}
	deadline, ok := saveCtx.Deadline()
	if !ok {
		t.Fatal("save context has no deadline")
	}
	if remaining := time.Until(deadline); remaining <= 0 || remaining > metadataSaveTimeout {
		t.Fatalf("save context remaining time = %s", remaining)
	}
}

func TestAnalysisLoggerFallsBackWhenMissing(t *testing.T) {
	t.Parallel()
	if analysisLogger(nil) == nil {
		t.Fatal("nil logger")
	}
	logger := zap.NewNop()
	if analysisLogger(logger) != logger {
		t.Fatal("existing logger was replaced")
	}
}
