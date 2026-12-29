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

	"github.com/pipe-cd/pipecd/pkg/filestore"
	"github.com/pipe-cd/pipecd/pkg/filestore/filestoretest"
	"github.com/pipe-cd/pipecd/pkg/model"
)

func TestFileStoreGet(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	store := filestoretest.NewMockStore(ctrl)

	testcases := []struct {
		name         string
		deploymentID string
		stageID      string
		retriedCount int32

		content   string
		readerErr error

		expectedCompleted bool
		expectedRowLength int
		expectedErr       error
	}{
		{
			name:         "file not found in filestore",
			deploymentID: "deployment-id",
			stageID:      "stage-id",
			retriedCount: 0,

			content:   "",
			readerErr: filestore.ErrNotFound,

			expectedErr: filestore.ErrNotFound,
		},
		{
			name:         "incomplete logs",
			deploymentID: "deployment-id",
			stageID:      "stage-id",
			retriedCount: 0,

			content: `
				{"index":1,"log":"Hello 1","severity":0,"created_at":1590499431}
				{"index":2,"log":"Hello 2","severity":0,"created_at":1590499432}`,
			expectedRowLength: 2,
			expectedCompleted: false,
			expectedErr:       nil,
		},
		{
			name:         "incomplete multiple line logs",
			deploymentID: "deployment-id",
			stageID:      "stage-id",
			retriedCount: 0,

			content: `
				{"index":1,"log":"Hello 1\nWorld","severity":0,"created_at":1590499431}
				{"index":2,"log":"Hello 2\nPiped,\nThank you.","severity":0,"created_at":1590499432}`,
			expectedRowLength: 2,
			expectedCompleted: false,
			expectedErr:       nil,
		},
		{
			name:         "complete logs",
			deploymentID: "deployment-id",
			stageID:      "stage-id",
			retriedCount: 0,

			content: `
				{"index":1,"log":"Hello 1","severity":1,"created_at":1590499431}
				{"index":2,"log":"Hello 2","severity":1,"created_at":1590499432}
EOL`,
			expectedRowLength: 2,
			expectedCompleted: true,
			expectedErr:       nil,
		},
	}

	fs := stageLogFileStore{
		filestore: store,
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			path := stageLogPath(tc.deploymentID, tc.stageID, tc.retriedCount)
			reader := io.NopCloser(strings.NewReader(tc.content))
			store.EXPECT().GetReader(context.TODO(), path).Return(reader, tc.readerErr)
			lf, err := fs.Get(context.TODO(), tc.deploymentID, tc.stageID, tc.retriedCount)
			if err != nil {
				if tc.expectedErr == nil {
					assert.NoError(t, err)
					return
				}
				assert.Error(t, err, tc.expectedErr)
				return
			}
			assert.Equal(t, tc.expectedRowLength, len(lf.Blocks))
			assert.Equal(t, tc.expectedCompleted, lf.Completed)
		})
	}
}

type failingReader struct {
	data         string
	err          error
	withData     bool
	returnedData bool
}

func (r *failingReader) Read(p []byte) (int, error) {
	if !r.returnedData {
		r.returnedData = true
		n := copy(p, r.data)
		if r.withData {
			return n, r.err
		}
		return n, nil
	}
	return 0, r.err
}

func marshalLogBlock(t *testing.T, lb *model.LogBlock) string {
	t.Helper()
	raw, err := json.Marshal(lb)
	require.NoError(t, err)
	return string(raw)
}

func TestFileStoreGetEdgeCases(t *testing.T) {
	bigBlock := &model.LogBlock{
		Index:     1,
		Log:       strings.Repeat("a", bufio.MaxScanTokenSize+1024),
		Severity:  model.LogSeverity_INFO,
		CreatedAt: 1590499431,
	}
	escapedBigBlock := &model.LogBlock{
		Index:     1,
		Log:       strings.Repeat("\n", 35*1024),
		Severity:  model.LogSeverity_INFO,
		CreatedAt: 1590499431,
	}
	crBlock := &model.LogBlock{
		Index:     1,
		Log:       "line1\rline2",
		Severity:  model.LogSeverity_INFO,
		CreatedAt: 1590499431,
	}
	tailBlock := &model.LogBlock{
		Index:     2,
		Log:       "tail",
		Severity:  model.LogSeverity_SUCCESS,
		CreatedAt: 1590499432,
	}
	readErr := errors.New("stream reset")

	testcases := []struct {
		name      string
		reader    io.Reader
		expected  logFragment
		expectErr error
		wantErr   bool
	}{
		{
			name:   "oversized block followed by tail block and EOL",
			reader: strings.NewReader(marshalLogBlock(t, bigBlock) + "\n" + marshalLogBlock(t, tailBlock) + "\nEOL"),
			expected: logFragment{
				Blocks:    []*model.LogBlock{bigBlock, tailBlock},
				Completed: true,
			},
		},
		{
			name:   "oversized block at EOF without newline",
			reader: strings.NewReader(marshalLogBlock(t, bigBlock)),
			expected: logFragment{
				Blocks:    []*model.LogBlock{bigBlock},
				Completed: false,
			},
		},
		{
			name:   "json-escaped block exceeding 64 KiB serialized",
			reader: strings.NewReader(marshalLogBlock(t, escapedBigBlock) + "\n" + marshalLogBlock(t, tailBlock) + "\nEOL"),
			expected: logFragment{
				Blocks:    []*model.LogBlock{escapedBigBlock, tailBlock},
				Completed: true,
			},
		},
		{
			name:   "crlf line endings with blank lines and EOL",
			reader: strings.NewReader(marshalLogBlock(t, crBlock) + "\r\n\r\n" + marshalLogBlock(t, tailBlock) + "\r\nEOL\r\n"),
			expected: logFragment{
				Blocks:    []*model.LogBlock{crBlock, tailBlock},
				Completed: true,
			},
		},
		{
			name:   "EOL with lone trailing CR at EOF",
			reader: strings.NewReader(marshalLogBlock(t, tailBlock) + "\nEOL\r"),
			expected: logFragment{
				Blocks:    []*model.LogBlock{tailBlock},
				Completed: true,
			},
		},
		{
			name:   "content after EOL is ignored",
			reader: strings.NewReader(marshalLogBlock(t, tailBlock) + "\nEOL\nnot-json"),
			expected: logFragment{
				Blocks:    []*model.LogBlock{tailBlock},
				Completed: true,
			},
		},
		{
			name:   "empty file",
			reader: strings.NewReader(""),
			expected: logFragment{
				Blocks:    []*model.LogBlock{},
				Completed: false,
			},
		},
		{
			name:   "newline-only file",
			reader: strings.NewReader("\n\n"),
			expected: logFragment{
				Blocks:    []*model.LogBlock{},
				Completed: false,
			},
		},
		{
			name: "read error after valid block",
			reader: &failingReader{
				data: marshalLogBlock(t, tailBlock) + "\n",
				err:  readErr,
			},
			expectErr: readErr,
		},
		{
			name: "read error returned with partial bytes",
			reader: &failingReader{
				data:     `{"index":1,"log":"trun`,
				err:      readErr,
				withData: true,
			},
			expectErr: readErr,
		},
		{
			name:    "malformed json line",
			reader:  strings.NewReader("not-json\n"),
			wantErr: true,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()
			mockFS := filestoretest.NewMockStore(ctrl)
			path := stageLogPath("deployment-id", "stage-id", 0)
			mockFS.EXPECT().GetReader(context.TODO(), path).Return(io.NopCloser(tc.reader), nil)

			fs := stageLogFileStore{filestore: mockFS}
			lf, err := fs.Get(context.TODO(), "deployment-id", "stage-id", 0)
			if tc.expectErr != nil {
				assert.ErrorIs(t, err, tc.expectErr)
				assert.Equal(t, logFragment{}, lf)
				return
			}
			if tc.wantErr {
				assert.Error(t, err)
				assert.Equal(t, logFragment{}, lf)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.expected, lf)
		})
	}
}
