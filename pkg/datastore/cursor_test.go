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

package datastore

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncodeCursor(t *testing.T) {
	t.Parallel()

	orders := []Order{
		{Field: "UpdatedAt", Direction: Desc},
		{Field: "Id", Direction: Asc},
	}

	testcases := []struct {
		name      string
		orders    []Order
		data      map[string]any
		want      string
		wantErr   error
		expectErr bool
	}{
		{
			name:   "encodes only ordering fields",
			orders: orders,
			data: map[string]any{
				"Id":        "object-id",
				"CreatedAt": int64(99),
				"UpdatedAt": int64(100),
			},
			want: base64.StdEncoding.EncodeToString([]byte(`{"Id":"object-id","UpdatedAt":100}`)),
		},
		{
			name:   "missing ordering field returns ErrInvalidCursor",
			orders: orders,
			data: map[string]any{
				"Id": "object-id",
			},
			wantErr: ErrInvalidCursor,
		},
		{
			name:   "empty orders preserves iterator empty-object encoding",
			orders: nil,
			data: map[string]any{
				"Id": "object-id",
			},
			want: base64.StdEncoding.EncodeToString([]byte(`{}`)),
		},
		{
			name:   "unmarshalable value returns error",
			orders: orders,
			data: map[string]any{
				"Id":        "object-id",
				"UpdatedAt": make(chan int),
			},
			expectErr: true,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := EncodeCursor(tc.orders, tc.data)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				assert.Empty(t, got)
				return
			}
			if tc.expectErr {
				assert.Error(t, err)
				assert.Empty(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
