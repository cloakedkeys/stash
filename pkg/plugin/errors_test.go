package plugin

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func receive(t *testing.T, ch <-chan Error) Error {
	t.Helper()
	select {
	case e := <-ch:
		return e
	case <-time.After(5 * time.Second):
		require.Fail(t, "no message")
		return Error{}
	}
}

func TestErrorNotifierLimitsMessages(t *testing.T) {
	const interval = 200 * time.Millisecond
	n := newErrorNotifier(interval)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// nobody is listening
	n.report("a", "A", "lost")

	ch := n.subscribe(ctx)
	other := n.subscribe(ctx)
	for i := 0; i < 100; i++ {
		n.report("a", "A", "error")
	}
	n.report("a", "A", "last error")
	n.report("b", "B", "another plugin")

	assert.Equal(t, Error{"a", "A", "error", 1}, receive(t, ch))
	assert.Equal(t, Error{"b", "B", "another plugin", 1}, receive(t, ch))
	assert.Empty(t, ch, "the others wait")

	assert.Equal(t, Error{"a", "A", "last error", 100}, receive(t, ch))
	assert.Len(t, other, 3)

	// once it's quiet, a new error is sent right away again
	require.Eventually(t, func() bool {
		n.mu.Lock()
		defer n.mu.Unlock()
		return len(n.waiting) == 0
	}, 5*time.Second, 10*time.Millisecond)
	n.report("a", "A", "new")
	assert.Equal(t, Error{"a", "A", "new", 1}, receive(t, ch))

	cancel()
	require.Eventually(t, func() bool {
		n.mu.Lock()
		defer n.mu.Unlock()
		return len(n.subscribers) == 0
	}, 5*time.Second, 10*time.Millisecond)
	n.report("a", "A", "nobody is listening")
}

func TestErrorNotifierNeverWaitsForSubscribers(t *testing.T) {
	n := newErrorNotifier(time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := n.subscribe(ctx)

	for i := 0; i < cap(ch)*2; i++ {
		n.report(strings.Repeat("x", i+1), "", "error")
	}
	assert.Len(t, ch, cap(ch))
}

func TestShortenMessage(t *testing.T) {
	assert.Equal(t, "short", shortenMessage(" short\n"))
	assert.Equal(t, strings.Repeat("ä", 300)+"…", shortenMessage(strings.Repeat("ä", 301)))
	// a websocket is closed for invalid text
	assert.Equal(t, "a\uFFFDb", shortenMessage("a\xffb"))
}

func TestReportErrorWithoutNotifier(t *testing.T) {
	Cache{}.ReportError("a", "error")
}
