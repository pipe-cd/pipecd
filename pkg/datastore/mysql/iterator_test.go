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

package mysql

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pipe-cd/pipecd/pkg/datastore"
)

type dummyDoc struct {
	val map[string]any
}

func (d *dummyDoc) Data() map[string]any {
	return d.val
}

func TestCursor(t *testing.T) {
	testcases := []struct {
		name         string
		iter         Iterator
		expectCursor string
		expectErr    bool
	}{
		{
			name:      "invalid cursor error returns on last is nil",
			iter:      Iterator{},
			expectErr: true,
		},
		{
			name: "valid last cursor",
			iter: Iterator{
				last: &dummyDoc{
					val: map[string]any{
						"Id":        "object-id",
						"CreatedAt": 100,
						"UpdatedAt": 100,
					},
				},
				orders: []datastore.Order{
					{
						Field:     "UpdatedAt",
						Direction: datastore.Desc,
					},
					{
						Field:     "Id",
						Direction: datastore.Asc,
					},
				},
			},
			expectCursor: func() string {
				return base64.StdEncoding.EncodeToString([]byte(`{"Id":"object-id","UpdatedAt":100}`))
			}(),
			expectErr: false,
		},
		{
			name: "invalid last cursor: field name of cursor data in snake_case",
			iter: Iterator{
				last: &dummyDoc{
					val: map[string]any{
						"id":         "object-id",
						"created_at": 100,
						"updated_at": 100,
					},
				},
				orders: []datastore.Order{
					{
						Field:     "UpdatedAt",
						Direction: datastore.Desc,
					},
					{
						Field:     "Id",
						Direction: datastore.Asc,
					},
				},
			},
			expectErr: true,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			cursor, err := tc.iter.Cursor()
			assert.Equal(t, tc.expectCursor, cursor)
			assert.Equal(t, tc.expectErr, err != nil)
		})
	}
}

func TestData(t *testing.T) {
	testcases := []struct {
		name         string
		rowData      string
		expectedData map[string]any
	}{
		{
			name:    "valid data",
			rowData: `{"id": "object-id", "name": "app-1", "updated_at": 100, "created_at": 100}`,
			expectedData: map[string]any{
				"Id":        "object-id",
				"Name":      "app-1",
				"UpdatedAt": float64(100),
				"CreatedAt": float64(100),
			},
		},
		{
			name:    "valid nested data",
			rowData: `{"id": "object-id", "sync_state": { "status": 1 }, "updated_at": 100, "created_at": 100}`,
			expectedData: map[string]any{
				"Id": "object-id",
				"SyncState": map[string]any{
					"Status": float64(1),
				},
				"UpdatedAt": float64(100),
				"CreatedAt": float64(100),
			},
		},
		{
			name:         "invalid json returns empty map",
			rowData:      `not-valid-json`,
			expectedData: map[string]any{},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			converter := &rowDataConverter{val: tc.rowData}
			data := converter.Data()
			assert.Equal(t, tc.expectedData, data)
		})
	}
}

func TestConvertKeys(t *testing.T) {
	t.Parallel()

	// Non-idempotent converter ensures each key is visited exactly once without
	// re-iterating newly inserted keys.
	addPrefix := func(k string) string {
		return "p_" + k
	}

	input := json.RawMessage(`{"a":1,"b":{"c":2},"d":3,"e":null}`)
	got := convertKeys(input, addPrefix)

	var gotMap, wantMap map[string]any
	assert.NoError(t, json.Unmarshal(got, &gotMap))
	assert.NoError(t, json.Unmarshal([]byte(`{"p_a":1,"p_b":{"p_c":2},"p_d":3,"p_e":null}`), &wantMap))
	assert.Equal(t, wantMap, gotMap)
}
