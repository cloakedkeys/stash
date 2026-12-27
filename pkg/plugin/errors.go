package plugin

import (
	"context"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// errorInterval is the least time between two messages about a plugin. A
	// hook can fail for each of the thousands of scenes in a task.
	errorInterval = 10 * time.Second

	maxErrorMessageLength = 300
)

// Error is a message about a plugin that failed.
type Error struct {
	PluginID   string
	PluginName string
	// Message is from the latest error
	Message string
	// Count is the number of errors since the last message
	Count int
}

// errorNotifier passes the errors of plugins on to whoever wants to know.
type errorNotifier struct {
	interval time.Duration

	mu          sync.Mutex
	subscribers map[chan Error]struct{}
	// errors since the last message, for the plugins which had one within the
	// interval
	waiting map[string]*Error
}

func newErrorNotifier(interval time.Duration) *errorNotifier {
	return &errorNotifier{
		interval:    interval,
		subscribers: make(map[chan Error]struct{}),
		waiting:     make(map[string]*Error),
	}
}

func (n *errorNotifier) subscribe(ctx context.Context) <-chan Error {
	const buffer = 20
	ch := make(chan Error, buffer)

	n.mu.Lock()
	n.subscribers[ch] = struct{}{}
	n.mu.Unlock()

	context.AfterFunc(ctx, func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		delete(n.subscribers, ch)
		close(ch)
	})

	return ch
}

func (n *errorNotifier) report(id, name, message string) {
	n.mu.Lock()
	defer n.mu.Unlock()

	if len(n.subscribers) == 0 {
		return
	}

	message = shortenMessage(message)

	if w, ok := n.waiting[id]; ok {
		w.PluginName = name
		w.Message = message
		w.Count++
		return
	}

	n.send(Error{PluginID: id, PluginName: name, Message: message, Count: 1})
	n.wait(id)
}

// wait collects the errors of a plugin for the interval, then sends them as one
// message. Assumes lock held.
func (n *errorNotifier) wait(id string) {
	n.waiting[id] = &Error{PluginID: id}

	time.AfterFunc(n.interval, func() {
		n.mu.Lock()
		defer n.mu.Unlock()

		w := n.waiting[id]
		delete(n.waiting, id)
		if w.Count > 0 {
			n.send(*w)
			n.wait(id)
		}
	})
}

// send assumes lock held.
func (n *errorNotifier) send(e Error) {
	for ch := range n.subscribers {
		select {
		case ch <- e:
		default:
			// the log has it as well, so plugins don't have to wait
		}
	}
}

func shortenMessage(s string) string {
	s = strings.TrimSpace(strings.ToValidUTF8(s, string(utf8.RuneError)))
	runes := []rune(s)
	if len(runes) > maxErrorMessageLength {
		return string(runes[:maxErrorMessageLength]) + "…"
	}
	return s
}

// SubscribeErrors returns the errors of plugins until ctx is done. For each
// plugin, there's at most one message in 10 seconds.
func (c Cache) SubscribeErrors(ctx context.Context) <-chan Error {
	return c.errors.subscribe(ctx)
}

// ReportError tells subscribers that a plugin failed. It doesn't log the error.
func (c Cache) ReportError(pluginID string, message string) {
	if c.errors == nil {
		return
	}

	name := pluginID
	if p := c.getPlugin(pluginID); p != nil {
		name = p.getName()
	}
	c.errors.report(pluginID, name, message)
}
