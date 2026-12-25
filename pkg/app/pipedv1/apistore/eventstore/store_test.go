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

package eventstore

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/atomic"
	"go.uber.org/zap/zaptest"
	"google.golang.org/grpc"

	"github.com/pipe-cd/pipecd/pkg/app/server/service/pipedservice"
	"github.com/pipe-cd/pipecd/pkg/model"
)

type fakeAPIClient struct {
	listEventsFunc func(ctx context.Context, req *pipedservice.ListEventsRequest, opts ...grpc.CallOption) (*pipedservice.ListEventsResponse, error)
}

func (f *fakeAPIClient) ListEvents(ctx context.Context, req *pipedservice.ListEventsRequest, opts ...grpc.CallOption) (*pipedservice.ListEventsResponse, error) {
	return f.listEventsFunc(ctx, req, opts...)
}

func TestNewStore(t *testing.T) {
	t.Parallel()

	s := NewStore(&fakeAPIClient{}, time.Second, zaptest.NewLogger(t))
	require.NotNil(t, s)
	require.NotNil(t, s.Lister())

	got := s.Lister().ListNotHandled("event-1", map[string]string{"env": "prod"}, 0, 10)
	assert.Empty(t, got)
}

func TestStore_sync(t *testing.T) {
	t.Parallel()

	keyA := model.MakeEventKey("event-a", map[string]string{"env": "prod"})
	keyB := model.MakeEventKey("event-b", map[string]string{"env": "dev"})

	t.Run("groups events by key and sends expected request", func(t *testing.T) {
		t.Parallel()

		var capturedReq *pipedservice.ListEventsRequest
		client := &fakeAPIClient{
			listEventsFunc: func(_ context.Context, req *pipedservice.ListEventsRequest, _ ...grpc.CallOption) (*pipedservice.ListEventsResponse, error) {
				capturedReq = req
				return &pipedservice.ListEventsResponse{
					Events: []*model.Event{
						{Id: "a-2", EventKey: keyA, CreatedAt: 200},
						{Id: "b-1", EventKey: keyB, CreatedAt: 150},
						{Id: "a-1", EventKey: keyA, CreatedAt: 100},
					},
				}, nil
			},
		}

		s := NewStore(client, time.Second, zaptest.NewLogger(t)).(*store)
		before := time.Now().Add(-cacheTTL).Unix()
		err := s.sync(context.Background())
		after := time.Now().Add(-cacheTTL).Unix()

		require.NoError(t, err)
		require.NotNil(t, capturedReq)
		assert.Equal(t, pipedservice.ListOrder_DESC, capturedReq.Order)
		assert.Equal(t, pipedservice.ListEventsRequest_NOT_HANDLED, capturedReq.Status)
		assert.GreaterOrEqual(t, capturedReq.From, before)
		assert.LessOrEqual(t, capturedReq.From, after)

		gotA := s.ListNotHandled("event-a", map[string]string{"env": "prod"}, 0, 10)
		assert.Equal(t, []*model.Event{
			{Id: "a-2", EventKey: keyA, CreatedAt: 200},
			{Id: "a-1", EventKey: keyA, CreatedAt: 100},
		}, gotA)

		gotB := s.ListNotHandled("event-b", map[string]string{"env": "dev"}, 0, 10)
		assert.Equal(t, []*model.Event{
			{Id: "b-1", EventKey: keyB, CreatedAt: 150},
		}, gotB)
	})

	t.Run("empty response clears existing cache", func(t *testing.T) {
		t.Parallel()

		client := &fakeAPIClient{
			listEventsFunc: func(_ context.Context, _ *pipedservice.ListEventsRequest, _ ...grpc.CallOption) (*pipedservice.ListEventsResponse, error) {
				return &pipedservice.ListEventsResponse{}, nil
			},
		}

		s := NewStore(client, time.Second, zaptest.NewLogger(t)).(*store)
		s.notHandledEvents.Store(map[string][]*model.Event{
			keyA: {{Id: "a-1", EventKey: keyA, CreatedAt: 100}},
		})

		err := s.sync(context.Background())
		require.NoError(t, err)
		assert.Empty(t, s.ListNotHandled("event-a", map[string]string{"env": "prod"}, 0, 10))
	})

	t.Run("api error returns error and preserves previous cache", func(t *testing.T) {
		t.Parallel()

		expectedErr := errors.New("rpc unavailable")
		client := &fakeAPIClient{
			listEventsFunc: func(_ context.Context, _ *pipedservice.ListEventsRequest, _ ...grpc.CallOption) (*pipedservice.ListEventsResponse, error) {
				return nil, expectedErr
			},
		}

		s := NewStore(client, time.Second, zaptest.NewLogger(t)).(*store)
		cached := []*model.Event{{Id: "a-1", EventKey: keyA, CreatedAt: 100}}
		s.notHandledEvents.Store(map[string][]*model.Event{
			keyA: cached,
		})

		err := s.sync(context.Background())
		require.ErrorIs(t, err, expectedErr)
		assert.Equal(t, cached, s.ListNotHandled("event-a", map[string]string{"env": "prod"}, 0, 10))
	})
}

func TestStore_ListNotHandled(t *testing.T) {
	t.Parallel()

	labelsProd := map[string]string{"env": "prod"}
	keyProd := model.MakeEventKey("image-pushed", labelsProd)
	events := []*model.Event{
		{Id: "e-3", EventKey: keyProd, CreatedAt: 300},
		{Id: "e-2", EventKey: keyProd, CreatedAt: 200},
		{Id: "e-1", EventKey: keyProd, CreatedAt: 100},
	}

	testcases := []struct {
		name          string
		uninitialized bool
		eventName     string
		labels        map[string]string
		minCreatedAt  int64
		limit         int
		expected      []*model.Event
	}{
		{
			name:         "zero limit returns empty slice",
			eventName:    "image-pushed",
			labels:       labelsProd,
			minCreatedAt: 0,
			limit:        0,
			expected:     []*model.Event{},
		},
		{
			name:          "uninitialized atomic value returns empty slice",
			uninitialized: true,
			eventName:     "image-pushed",
			labels:        labelsProd,
			minCreatedAt:  0,
			limit:         10,
			expected:      []*model.Event{},
		},
		{
			name:         "missing key returns empty slice",
			eventName:    "other-event",
			labels:       labelsProd,
			minCreatedAt: 0,
			limit:        10,
			expected:     []*model.Event{},
		},
		{
			name:         "mismatched labels returns empty slice",
			eventName:    "image-pushed",
			labels:       map[string]string{"env": "staging"},
			minCreatedAt: 0,
			limit:        10,
			expected:     []*model.Event{},
		},
		{
			name:         "returns all matching events",
			eventName:    "image-pushed",
			labels:       labelsProd,
			minCreatedAt: 100,
			limit:        10,
			expected:     events,
		},
		{
			name:         "filters events older than minCreatedAt",
			eventName:    "image-pushed",
			labels:       labelsProd,
			minCreatedAt: 200,
			limit:        10,
			expected:     events[:2],
		},
		{
			name:         "stops when limit is reached",
			eventName:    "image-pushed",
			labels:       labelsProd,
			minCreatedAt: 0,
			limit:        2,
			expected:     events[:2],
		},
		{
			name:         "returns empty when all events are older than minCreatedAt",
			eventName:    "image-pushed",
			labels:       labelsProd,
			minCreatedAt: 301,
			limit:        10,
			expected:     []*model.Event{},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := &store{}
			if !tc.uninitialized {
				s.notHandledEvents.Store(map[string][]*model.Event{
					keyProd: events,
				})
			}

			got := s.ListNotHandled(tc.eventName, tc.labels, tc.minCreatedAt, tc.limit)
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestStore_Run(t *testing.T) {
	t.Parallel()

	t.Run("returns error when initial sync fails", func(t *testing.T) {
		t.Parallel()

		expectedErr := errors.New("initial sync failed")
		s := &store{
			apiClient: &fakeAPIClient{
				listEventsFunc: func(_ context.Context, _ *pipedservice.ListEventsRequest, _ ...grpc.CallOption) (*pipedservice.ListEventsResponse, error) {
					return nil, expectedErr
				},
			},
			syncInterval: time.Hour,
			logger:       zaptest.NewLogger(t),
		}

		err := s.Run(context.Background())
		require.ErrorIs(t, err, expectedErr)
	})

	t.Run("syncs periodically, tolerates transient error, and stops on context cancel", func(t *testing.T) {
		t.Parallel()

		key := model.MakeEventKey("deploy-event", map[string]string{"env": "prod"})
		var calls atomic.Int32

		s := &store{
			apiClient: &fakeAPIClient{
				listEventsFunc: func(_ context.Context, _ *pipedservice.ListEventsRequest, _ ...grpc.CallOption) (*pipedservice.ListEventsResponse, error) {
					switch calls.Inc() {
					case 1:
						return &pipedservice.ListEventsResponse{
							Events: []*model.Event{{Id: "e-1", EventKey: key, CreatedAt: 100}},
						}, nil
					case 2:
						return nil, errors.New("transient error")
					default:
						return &pipedservice.ListEventsResponse{
							Events: []*model.Event{{Id: "e-2", EventKey: key, CreatedAt: 200}},
						}, nil
					}
				},
			},
			syncInterval: 10 * time.Millisecond,
			logger:       zaptest.NewLogger(t),
		}
		s.notHandledEvents.Store(make(map[string][]*model.Event))

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		var runErr error
		go func() {
			defer close(done)
			runErr = s.Run(ctx)
		}()

		waitForStop := func() bool {
			select {
			case <-done:
				return true
			case <-time.After(2 * time.Second):
				return false
			}
		}

		var waited bool
		defer func() {
			cancel()
			if !waited && !waitForStop() {
				t.Error("timed out waiting for event store Run to stop")
			}
		}()

		require.Eventually(t, func() bool {
			got := s.ListNotHandled("deploy-event", map[string]string{"env": "prod"}, 0, 10)
			return calls.Load() >= 3 && len(got) == 1 && got[0].Id == "e-2"
		}, 2*time.Second, 10*time.Millisecond)

		cancel()
		waited = true
		require.True(t, waitForStop(), "timed out waiting for event store Run to stop")
		require.NoError(t, runErr)
	})
}
