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

package stagelogstore

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"

	"github.com/pipe-cd/pipecd/pkg/cache"
	"github.com/pipe-cd/pipecd/pkg/cache/cachetest"
	"github.com/pipe-cd/pipecd/pkg/filestore/filestoretest"
	"github.com/pipe-cd/pipecd/pkg/model"
)

func TestMergeBlocks(t *testing.T) {
	testcases := []struct {
		name string

		before []*model.LogBlock
		after  []*model.LogBlock

		expected []*model.LogBlock
	}{
		{
			name:   "before is empty",
			before: []*model.LogBlock{},
			after: []*model.LogBlock{
				{
					Index:     1590000011,
					Log:       "log-1",
					Severity:  model.LogSeverity_SUCCESS,
					CreatedAt: 1590000010,
				},
				{
					Index:     1590000012,
					Log:       "log-2",
					Severity:  model.LogSeverity_ERROR,
					CreatedAt: 1590000020,
				},
			},
			expected: []*model.LogBlock{
				{
					Index:     1590000011,
					Log:       "log-1",
					Severity:  model.LogSeverity_SUCCESS,
					CreatedAt: 1590000010,
				},
				{
					Index:     1590000012,
					Log:       "log-2",
					Severity:  model.LogSeverity_ERROR,
					CreatedAt: 1590000020,
				},
			},
		},
		{
			name: "after is empty",
			before: []*model.LogBlock{
				{
					Index:     1590000011,
					Log:       "log-1",
					Severity:  model.LogSeverity_SUCCESS,
					CreatedAt: 1590000010,
				},
				{
					Index:     1590000012,
					Log:       "log-2",
					Severity:  model.LogSeverity_ERROR,
					CreatedAt: 1590000020,
				},
			},
			after: []*model.LogBlock{},
			expected: []*model.LogBlock{
				{
					Index:     1590000011,
					Log:       "log-1",
					Severity:  model.LogSeverity_SUCCESS,
					CreatedAt: 1590000010,
				},
				{
					Index:     1590000012,
					Log:       "log-2",
					Severity:  model.LogSeverity_ERROR,
					CreatedAt: 1590000020,
				},
			},
		},
		{
			name: "append without duplicating",
			before: []*model.LogBlock{
				{
					Index:     1590000011,
					Log:       "log-1",
					Severity:  model.LogSeverity_SUCCESS,
					CreatedAt: 1590000010,
				},
				{
					Index:     1590000012,
					Log:       "log-2",
					Severity:  model.LogSeverity_ERROR,
					CreatedAt: 1590000020,
				},
			},
			after: []*model.LogBlock{
				{
					Index:     1590000013,
					Log:       "log-3",
					Severity:  model.LogSeverity_SUCCESS,
					CreatedAt: 1590000030,
				},
				{
					Index:     1590000014,
					Log:       "log-4",
					Severity:  model.LogSeverity_ERROR,
					CreatedAt: 1590000040,
				},
			},
			expected: []*model.LogBlock{
				{
					Index:     1590000011,
					Log:       "log-1",
					Severity:  model.LogSeverity_SUCCESS,
					CreatedAt: 1590000010,
				},
				{
					Index:     1590000012,
					Log:       "log-2",
					Severity:  model.LogSeverity_ERROR,
					CreatedAt: 1590000020,
				},
				{
					Index:     1590000013,
					Log:       "log-3",
					Severity:  model.LogSeverity_SUCCESS,
					CreatedAt: 1590000030,
				},
				{
					Index:     1590000014,
					Log:       "log-4",
					Severity:  model.LogSeverity_ERROR,
					CreatedAt: 1590000040,
				},
			},
		},

		{
			name: "append with deduplicating",
			before: []*model.LogBlock{
				{
					Index:     1590000011,
					Log:       "log-1",
					Severity:  model.LogSeverity_SUCCESS,
					CreatedAt: 1590000010,
				},
				{
					Index:     1590000012,
					Log:       "log-2",
					Severity:  model.LogSeverity_ERROR,
					CreatedAt: 1590000020,
				},
			},
			after: []*model.LogBlock{
				{
					Index:     1590000012,
					Log:       "log-2",
					Severity:  model.LogSeverity_ERROR,
					CreatedAt: 1590000020,
				},
				{
					Index:     1590000013,
					Log:       "log-3",
					Severity:  model.LogSeverity_SUCCESS,
					CreatedAt: 1590000030,
				},
			},
			expected: []*model.LogBlock{
				{
					Index:     1590000011,
					Log:       "log-1",
					Severity:  model.LogSeverity_SUCCESS,
					CreatedAt: 1590000010,
				},
				{
					Index:     1590000012,
					Log:       "log-2",
					Severity:  model.LogSeverity_ERROR,
					CreatedAt: 1590000020,
				},
				{
					Index:     1590000013,
					Log:       "log-3",
					Severity:  model.LogSeverity_SUCCESS,
					CreatedAt: 1590000030,
				},
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			actual := mergeBlocks(tc.before, tc.after)
			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestStoreLargeAndFailingLogs(t *testing.T) {
	bigBlock := &model.LogBlock{
		Index:     1,
		Log:       strings.Repeat("x", bufio.MaxScanTokenSize+1024),
		Severity:  model.LogSeverity_INFO,
		CreatedAt: 1590499431,
	}
	tailBlock := &model.LogBlock{
		Index:     2,
		Log:       "done",
		Severity:  model.LogSeverity_SUCCESS,
		CreatedAt: 1590499432,
	}
	completeContent := marshalLogBlock(t, bigBlock) + "\n" + marshalLogBlock(t, tailBlock) + "\nEOL"
	readErr := errors.New("read failed")
	const (
		depID        = "dep-1"
		stageID      = "stage-1"
		retriedCount = int32(0)
	)
	path := stageLogPath(depID, stageID, retriedCount)
	key := cacheKey(depID, stageID, retriedCount)

	t.Run("AppendLogsFromLastCheckpoint rejects overwrite when completed log has block over 64 KiB", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockFS := filestoretest.NewMockStore(ctrl)
		mockCache := cachetest.NewMockCache(ctrl)
		mockFS.EXPECT().GetReader(context.TODO(), path).Return(io.NopCloser(strings.NewReader(completeContent)), nil)

		s := NewStore(mockFS, mockCache, zap.NewNop())
		err := s.AppendLogsFromLastCheckpoint(context.TODO(), depID, stageID, retriedCount, []*model.LogBlock{{Index: 3, Log: "late"}}, false)
		assert.ErrorIs(t, err, ErrAlreadyCompleted)
	})

	t.Run("AppendLogsFromLastCheckpoint aborts on filestore read error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockFS := filestoretest.NewMockStore(ctrl)
		mockCache := cachetest.NewMockCache(ctrl)
		r := &failingReader{data: marshalLogBlock(t, tailBlock) + "\n", err: readErr}
		mockFS.EXPECT().GetReader(context.TODO(), path).Return(io.NopCloser(r), nil)

		s := NewStore(mockFS, mockCache, zap.NewNop())
		err := s.AppendLogsFromLastCheckpoint(context.TODO(), depID, stageID, retriedCount, []*model.LogBlock{{Index: 3, Log: "new"}}, false)
		assert.ErrorIs(t, err, readErr)
	})

	t.Run("FetchLogs returns and caches complete log with block over 64 KiB", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockFS := filestoretest.NewMockStore(ctrl)
		mockCache := cachetest.NewMockCache(ctrl)
		mockCache.EXPECT().Get(key).Return(nil, cache.ErrNotFound)
		mockFS.EXPECT().GetReader(context.TODO(), path).Return(io.NopCloser(strings.NewReader(completeContent)), nil)
		var cached logFragment
		mockCache.EXPECT().Put(key, gomock.Any()).DoAndReturn(func(_ string, data any) error {
			return json.Unmarshal(data.([]byte), &cached)
		})

		s := NewStore(mockFS, mockCache, zap.NewNop())
		blocks, completed, err := s.FetchLogs(context.TODO(), depID, stageID, retriedCount, 0)
		require.NoError(t, err)
		assert.True(t, completed)
		assert.Equal(t, []*model.LogBlock{bigBlock, tailBlock}, blocks)
		assert.Equal(t, logFragment{Blocks: []*model.LogBlock{bigBlock, tailBlock}, Completed: true}, cached)
	})

	t.Run("FetchLogs does not cache on filestore read error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockFS := filestoretest.NewMockStore(ctrl)
		mockCache := cachetest.NewMockCache(ctrl)
		mockCache.EXPECT().Get(key).Return(nil, cache.ErrNotFound)
		r := &failingReader{data: marshalLogBlock(t, tailBlock) + "\n", err: readErr}
		mockFS.EXPECT().GetReader(context.TODO(), path).Return(io.NopCloser(r), nil)

		s := NewStore(mockFS, mockCache, zap.NewNop())
		blocks, completed, err := s.FetchLogs(context.TODO(), depID, stageID, retriedCount, 0)
		assert.ErrorIs(t, err, readErr)
		assert.Nil(t, blocks)
		assert.False(t, completed)
	})
}
