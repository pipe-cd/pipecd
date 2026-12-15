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

package controller

import (
	"sync"
	"testing"
	"time"
)

func TestStopSignalKeepsTheFirstSignal(t *testing.T) {
	t.Parallel()
	signal, handler := NewStopSignal()
	handler.Cancel()
	handler.Timeout()
	handler.Terminate()

	if got := signal.Signal(); got != StopSignalCancel {
		t.Fatalf("Signal() = %s, want %s", got, StopSignalCancel)
	}
	select {
	case got := <-signal.Ch():
		if got != StopSignalCancel {
			t.Fatalf("received %s, want %s", got, StopSignalCancel)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the stop signal")
	}
	if _, ok := <-signal.Ch(); ok {
		t.Fatal("channel was not closed")
	}
}

func TestStopSignalConcurrentClose(t *testing.T) {
	t.Parallel()
	signal, handler := NewStopSignal()
	var wg sync.WaitGroup
	calls := []func(){handler.Cancel, handler.Timeout, handler.Terminate}
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			calls[i%len(calls)]()
		}()
	}
	wg.Wait()

	got := signal.Signal()
	if got != StopSignalCancel && got != StopSignalTimeout && got != StopSignalTerminate {
		t.Fatalf("Signal() = %s", got)
	}
	select {
	case <-signal.Ch():
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the stop signal")
	}
}
