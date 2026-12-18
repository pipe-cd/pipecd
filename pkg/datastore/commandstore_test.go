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

package datastore

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/pipe-cd/pipecd/pkg/model"
)

func TestCommandTimeoutOnlyAppliesWhilePending(t *testing.T) {
	for _, status := range []model.CommandStatus{
		model.CommandStatus_COMMAND_NOT_HANDLED_YET,
		model.CommandStatus_COMMAND_SUCCEEDED,
		model.CommandStatus_COMMAND_FAILED,
		model.CommandStatus_COMMAND_TIMEOUT,
	} {
		t.Run(status.String(), func(t *testing.T) {
			// The cleaner listed the command while it was pending. The update
			// reads its current state from the datastore.
			cmd := &model.Command{
				Id:        "command-id",
				PipedId:   "piped-id",
				Status:    status,
				Metadata:  map[string]string{model.MetadataKeyTriggeredDeploymentID: "deployment-id"},
				CreatedAt: 1,
				HandledAt: 2,
				UpdatedAt: 2,
			}
			ds := NewMockDataStore(gomock.NewController(t))
			ds.EXPECT().Update(gomock.Any(), gomock.Any(), cmd.Id, gomock.Any()).
				DoAndReturn(func(_ context.Context, _ Collection, _ string, update Updater) error {
					return update(cmd)
				})

			store := NewCommandStore(ds)
			require.NoError(t, store.UpdateStatus(t.Context(), cmd.Id, model.CommandStatus_COMMAND_TIMEOUT, nil, 3))
			if status == model.CommandStatus_COMMAND_NOT_HANDLED_YET {
				assert.Equal(t, model.CommandStatus_COMMAND_TIMEOUT, cmd.Status)
				assert.Empty(t, cmd.Metadata)
				assert.EqualValues(t, 3, cmd.HandledAt)
				return
			}
			assert.Equal(t, status, cmd.Status)
			assert.Equal(t, "deployment-id", cmd.Metadata[model.MetadataKeyTriggeredDeploymentID])
			assert.EqualValues(t, 2, cmd.HandledAt)
			assert.EqualValues(t, 2, cmd.UpdatedAt)
		})
	}
}

func TestAddCommand(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testcases := []struct {
		name      string
		command   *model.Command
		dsFactory func(*model.Command) DataStore
		wantErr   bool
	}{
		{
			name:      "Invalid command",
			command:   &model.Command{},
			dsFactory: func(d *model.Command) DataStore { return nil },
			wantErr:   true,
		},
		{
			name: "Valid command",
			command: &model.Command{
				Id:            "id",
				ApplicationId: "app-id",
				PipedId:       "piped-id",
				CreatedAt:     1,
				UpdatedAt:     1,
			},
			dsFactory: func(d *model.Command) DataStore {
				ds := NewMockDataStore(ctrl)
				ds.EXPECT().Create(gomock.Any(), gomock.Any(), d.Id, d)
				return ds
			},
			wantErr: false,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewCommandStore(tc.dsFactory(tc.command))
			err := s.Add(context.Background(), tc.command)
			assert.Equal(t, tc.wantErr, err != nil)
		})
	}
}

func TestGetCommand(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testcases := []struct {
		name    string
		id      string
		ds      DataStore
		wantErr bool
	}{
		{
			name: "successful fetch from datastore",
			id:   "id",
			ds: func() DataStore {
				ds := NewMockDataStore(ctrl)
				ds.EXPECT().
					Get(gomock.Any(), gomock.Any(), "id", &model.Command{}).
					Return(nil)
				return ds
			}(),
			wantErr: false,
		},
		{
			name: "failed fetch from datastore",
			id:   "id",
			ds: func() DataStore {
				ds := NewMockDataStore(ctrl)
				ds.EXPECT().
					Get(gomock.Any(), gomock.Any(), "id", &model.Command{}).
					Return(fmt.Errorf("err"))
				return ds
			}(),
			wantErr: true,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewCommandStore(tc.ds)
			_, err := s.Get(context.Background(), tc.id)
			assert.Equal(t, tc.wantErr, err != nil)
		})
	}
}

func TestListCommands(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	testcases := []struct {
		name    string
		opts    ListOptions
		ds      DataStore
		wantErr bool
	}{
		{
			name: "iterator done",
			opts: ListOptions{},
			ds: func() DataStore {
				it := NewMockIterator(ctrl)
				it.EXPECT().Close().Return(nil)
				it.EXPECT().
					Next(&model.Command{}).
					Return(ErrIteratorDone)

				ds := NewMockDataStore(ctrl)
				ds.EXPECT().
					Find(gomock.Any(), gomock.Any(), ListOptions{}).
					Return(it, nil)
				return ds
			}(),
			wantErr: false,
		},
		{
			name: "unexpected error occurred",
			opts: ListOptions{},
			ds: func() DataStore {
				it := NewMockIterator(ctrl)
				it.EXPECT().Close().Return(nil)
				it.EXPECT().
					Next(&model.Command{}).
					Return(fmt.Errorf("err"))

				ds := NewMockDataStore(ctrl)
				ds.EXPECT().
					Find(gomock.Any(), gomock.Any(), ListOptions{}).
					Return(it, nil)
				return ds
			}(),
			wantErr: true,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewCommandStore(tc.ds)
			_, err := s.List(context.Background(), tc.opts)
			assert.Equal(t, tc.wantErr, err != nil)
		})
	}
}
