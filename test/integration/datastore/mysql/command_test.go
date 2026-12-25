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
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pipe-cd/pipecd/pkg/datastore"
	"github.com/pipe-cd/pipecd/pkg/model"
)

func TestGetCommand(t *testing.T) {
	col := &collection{kind: "Command"}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	fakeCommand := &model.Command{
		Id:            "get-id",
		ApplicationId: "app-id",
		PipedId:       "piped-id",
		ProjectId:     "project-id",
		CreatedAt:     1,
		UpdatedAt:     1,
	}
	err := client.Create(ctx, col, "get-id", fakeCommand)
	require.NoError(t, err)

	testcases := []struct {
		name    string
		id      string
		want    *model.Command
		wantErr error
	}{
		{
			name:    "entity found",
			id:      "get-id",
			want:    fakeCommand,
			wantErr: nil,
		},
		{
			name:    "not found",
			id:      "id-wrong",
			want:    &model.Command{},
			wantErr: datastore.ErrNotFound,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			got := &model.Command{}
			err := client.Get(ctx, col, tc.id, got)
			assert.Equal(t, tc.wantErr, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestFindCommand(t *testing.T) {
	col := &collection{kind: "Command"}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	fakeCommand := &model.Command{
		Id:            "find-id-1",
		ApplicationId: "app-id",
		PipedId:       "find-piped-id",
		ProjectId:     "project-id",
		CreatedAt:     1,
		UpdatedAt:     1,
	}
	fakeCommand2 := &model.Command{
		Id:            "find-id-2",
		ApplicationId: "app-id",
		PipedId:       "find-piped-id",
		ProjectId:     "project-id",
		CreatedAt:     1,
		UpdatedAt:     1,
	}
	err := client.Create(ctx, col, "find-id-1", fakeCommand)
	require.NoError(t, err)
	err = client.Create(ctx, col, "find-id-2", fakeCommand2)
	require.NoError(t, err)

	testcases := []struct {
		name    string
		opts    datastore.ListOptions
		want    []*model.Command
		wantErr bool
	}{
		{
			name: "fetch by piped_id",
			opts: datastore.ListOptions{
				Filters: []datastore.ListFilter{
					{
						Field:    "PipedId",
						Operator: datastore.OperatorEqual,
						Value:    "find-piped-id",
					},
				},
			},
			want: []*model.Command{
				fakeCommand,
				fakeCommand2,
			},
			wantErr: false,
		},
		{
			name: "only cursor given",
			opts: datastore.ListOptions{
				Cursor: "cursor",
			},
			want:    []*model.Command{},
			wantErr: true,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			it, err := client.Find(ctx, col, tc.opts)
			assert.Equal(t, tc.wantErr, err != nil)
			got, err := listCommands(it)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func listCommands(it datastore.Iterator) ([]*model.Command, error) {
	ret := make([]*model.Command, 0)
	if it == nil {
		return ret, nil
	}
	defer it.Close()
	for {
		var v model.Command
		err := it.Next(&v)
		if errors.Is(err, datastore.ErrIteratorDone) {
			break
		}
		if err != nil {
			return nil, err
		}
		ret = append(ret, &v)
	}
	return ret, nil
}

func TestCreateCommand(t *testing.T) {
	col := &collection{kind: "Command"}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	fakeCommand := &model.Command{
		Id:            "create-id",
		ApplicationId: "app-id",
		PipedId:       "piped-id",
		ProjectId:     "project-id",
		CreatedAt:     1,
		UpdatedAt:     1,
	}
	err := client.Create(ctx, col, "create-id", fakeCommand)
	require.NoError(t, err)

	testcases := []struct {
		name    string
		id      string
		wantErr error
	}{
		{
			name:    "already exists",
			id:      "create-id",
			wantErr: datastore.ErrAlreadyExists,
		},
		{
			name:    "successful create",
			id:      "id-new",
			wantErr: nil,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			err := client.Create(ctx, col, tc.id, fakeCommand)
			assert.Equal(t, tc.wantErr, err)
		})
	}
}

func TestUpdateCommand(t *testing.T) {
	col := &collection{
		kind: "Command",
		factory: func() any {
			return &model.Command{}
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	fakeCommand := &model.Command{
		Id:            "update-id",
		ApplicationId: "app-id",
		PipedId:       "piped-id",
		ProjectId:     "project-id",
		CreatedAt:     1,
		UpdatedAt:     1,
	}
	err := client.Create(ctx, col, "update-id", fakeCommand)
	require.NoError(t, err)

	testcases := []struct {
		name    string
		id      string
		updater func(any) error
		wantErr error
	}{
		{
			name:    "not found",
			id:      "id-wrong",
			wantErr: datastore.ErrNotFound,
		},
		{
			name: "unable to update",
			id:   "update-id",
			updater: func(any) error {
				return fmt.Errorf("error")
			},
			wantErr: fmt.Errorf("error"),
		},
		{
			name: "successful update",
			id:   "update-id",
			updater: func(e any) error {
				v := e.(*model.Command)
				v.Status = model.CommandStatus_COMMAND_SUCCEEDED
				return nil
			},
			wantErr: nil,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			err := client.Update(ctx, col, tc.id, tc.updater)
			assert.Equal(t, tc.wantErr, err)
		})
	}
}

func TestConcurrentCommandUpdatesPreserveCommittedResult(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	observer, err := sql.Open("mysql", clientDSN)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, observer.Close()) })

	col := &collection{kind: "Command", factory: func() any { return &model.Command{} }}
	cmd := &model.Command{
		Id:        uuid.NewString(),
		PipedId:   "piped-id",
		ProjectId: "project-id",
		CreatedAt: 1,
		UpdatedAt: 1,
	}
	require.NoError(t, client.Create(ctx, col, cmd.Id, cmd))

	firstRead := make(chan struct{})
	commitFirst := make(chan struct{})
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- client.Update(ctx, col, cmd.Id, func(entity any) error {
			command := entity.(*model.Command)
			command.Status = model.CommandStatus_COMMAND_SUCCEEDED
			command.Metadata = map[string]string{model.MetadataKeyTriggeredDeploymentID: "deployment-id"}
			command.HandledAt = 2
			command.UpdatedAt = 3
			close(firstRead)
			select {
			case <-commitFirst:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	select {
	case <-firstRead:
	case err := <-firstDone:
		t.Fatalf("first update finished before reading the row: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	secondDone := make(chan error, 1)
	go func() {
		secondDone <- client.Update(ctx, col, cmd.Id, func(entity any) error {
			command := entity.(*model.Command)
			if command.Status != model.CommandStatus_COMMAND_SUCCEEDED ||
				command.Metadata[model.MetadataKeyTriggeredDeploymentID] != "deployment-id" ||
				command.HandledAt != 2 || command.UpdatedAt != 3 {
				return fmt.Errorf("second updater read a stale command: %v", command)
			}
			command.Commander = "second-writer"
			return nil
		})
	}()

	// Observe the database lock wait before allowing the first update to
	// commit, so the transactions overlap regardless of goroutine scheduling.
	const query = `SELECT EXISTS (
		SELECT 1 FROM performance_schema.data_lock_waits w
		JOIN performance_schema.data_locks l
			ON l.ENGINE_LOCK_ID = w.REQUESTING_ENGINE_LOCK_ID
		WHERE l.OBJECT_SCHEMA = DATABASE() AND l.OBJECT_NAME = 'Command'
	)`
	var secondEarlyErr error
	var secondFinishedEarly bool
	require.Eventually(t, func() bool {
		select {
		case secondEarlyErr = <-secondDone:
			secondFinishedEarly = true
			return true
		default:
		}
		var waiting bool
		return observer.QueryRowContext(ctx, query).Scan(&waiting) == nil && waiting
	}, 10*time.Second, 20*time.Millisecond, "second update did not reach the row lock")
	require.False(t, secondFinishedEarly, "second update finished before the first committed: %v", secondEarlyErr)
	close(commitFirst)
	require.NoError(t, <-firstDone)
	require.NoError(t, <-secondDone)

	var got model.Command
	require.NoError(t, client.Get(ctx, col, cmd.Id, &got))
	assert.Equal(t, model.CommandStatus_COMMAND_SUCCEEDED, got.Status)
	assert.Equal(t, "deployment-id", got.Metadata[model.MetadataKeyTriggeredDeploymentID])
	assert.EqualValues(t, 2, got.HandledAt)
	assert.EqualValues(t, 3, got.UpdatedAt)
	assert.Equal(t, "second-writer", got.Commander)
}
