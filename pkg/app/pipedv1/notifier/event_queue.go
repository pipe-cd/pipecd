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
	"sync"

	"go.uber.org/zap"

	"github.com/pipe-cd/pipecd/pkg/model"
)

type eventQueue struct {
	mu        sync.RWMutex
	closed    bool
	closeOnce sync.Once
	ch        chan model.NotificationEvent
	send      func(context.Context, model.NotificationEvent)
	logger    *zap.Logger
}

func newEventQueue(bufferSize int, send func(context.Context, model.NotificationEvent), logger *zap.Logger) *eventQueue {
	return &eventQueue{
		ch:     make(chan model.NotificationEvent, bufferSize),
		send:   send,
		logger: logger,
	}
}

func (q *eventQueue) run(ctx context.Context) error {
	for {
		select {
		case event, ok := <-q.ch:
			if !ok {
				return nil
			}
			q.send(ctx, event)
		case <-ctx.Done():
			return nil
		}
	}
}

func (q *eventQueue) notify(event model.NotificationEvent) {
	q.mu.RLock()
	defer q.mu.RUnlock()

	if q.closed {
		return
	}

	select {
	case q.ch <- event:
	default:
		q.logger.Warn("dropped notification event because the queue is full",
			zap.String("event-type", event.Type.String()),
		)
	}
}

func (q *eventQueue) close(ctx context.Context) {
	q.mu.Lock()
	q.closed = true
	q.closeOnce.Do(func() {
		close(q.ch)
	})
	q.mu.Unlock()

	// Send all remaining events.
	for {
		select {
		case event, ok := <-q.ch:
			if !ok {
				return
			}
			q.send(ctx, event)
		case <-ctx.Done():
			return
		}
	}
}
