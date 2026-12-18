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

package notifier

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/atomic"
	"go.uber.org/zap"

	config "github.com/pipe-cd/pipecd/pkg/configv1"
	"github.com/pipe-cd/pipecd/pkg/model"
)

func TestEventQueueNotifyAndCloseConcurrent(t *testing.T) {
	t.Parallel()

	sent := atomic.NewInt64(0)
	q := newEventQueue(16, func(ctx context.Context, event model.NotificationEvent) {
		sent.Inc()
	}, zap.NewNop())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runDone := make(chan error, 1)
	go func() {
		runDone <- q.run(ctx)
	}()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				q.notify(model.NotificationEvent{
					Type: model.NotificationEventType_EVENT_PIPED_STARTED,
				})
			}
		}()
	}

	time.Sleep(5 * time.Millisecond)
	q.close(context.Background())
	// Closing more than once must be safe and idempotent.
	q.close(context.Background())

	wg.Wait()
	require.NoError(t, <-runDone)
	assert.GreaterOrEqual(t, sent.Load(), int64(1))
}

func TestEventQueueNotifyWhenFullDoesNotBlock(t *testing.T) {
	t.Parallel()

	sent := atomic.NewInt64(0)
	q := newEventQueue(2, func(ctx context.Context, event model.NotificationEvent) {
		sent.Inc()
	}, zap.NewNop())

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 10; i++ {
			q.notify(model.NotificationEvent{
				Type: model.NotificationEventType_EVENT_PIPED_STOPPED,
			})
		}
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("notify blocked when event queue was full")
	}

	q.close(context.Background())
	assert.Equal(t, int64(2), sent.Load())
}

func TestEventQueueRunExitsOnClose(t *testing.T) {
	t.Parallel()

	q := newEventQueue(4, func(ctx context.Context, event model.NotificationEvent) {}, zap.NewNop())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runDone := make(chan error, 1)
	go func() {
		runDone <- q.run(ctx)
	}()

	q.close(context.Background())

	select {
	case err := <-runDone:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("run did not return after queue close")
	}
}

func TestSlackAndWebhookNotifyCloseConcurrent(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	slackSender, err := newSlackSender(
		"slack-test",
		config.NotificationReceiverSlack{HookURL: srv.URL},
		"https://pipecd.example.com",
		zap.NewNop(),
	)
	require.NoError(t, err)

	webhookSender := newWebhookSender(
		"webhook-test",
		config.NotificationReceiverWebhook{URL: srv.URL},
		"https://pipecd.example.com",
		zap.NewNop(),
	)

	senders := []sender{slackSender, webhookSender}
	for _, s := range senders {
		ctx, cancel := context.WithCancel(context.Background())
		runDone := make(chan error, 1)
		go func(snd sender) {
			runDone <- snd.Run(ctx)
		}(s)

		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func(snd sender) {
				defer wg.Done()
				for j := 0; j < 20; j++ {
					snd.Notify(model.NotificationEvent{
						Type: model.NotificationEventType_EVENT_PIPED_STARTED,
						Metadata: &model.NotificationEventPipedStarted{
							Id:        "piped-id",
							Name:      "piped-name",
							Version:   "v1.0.0",
							ProjectId: "project-1",
						},
					})
				}
			}(s)
		}

		cancel()
		require.NoError(t, <-runDone)
		s.Close(context.Background())
		wg.Wait()
	}
}
