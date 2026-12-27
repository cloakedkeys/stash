package api

import (
	"context"

	"github.com/stashapp/stash/internal/manager"
)

func (r *subscriptionResolver) PluginErrorSubscribe(ctx context.Context) (<-chan *PluginError, error) {
	ret := make(chan *PluginError)
	errors := manager.GetInstance().PluginCache.SubscribeErrors(ctx)

	go func() {
		defer close(ret)
		// closed when ctx is done
		for e := range errors {
			select {
			case ret <- &PluginError{
				PluginID:   e.PluginID,
				PluginName: e.PluginName,
				Message:    e.Message,
				Count:      e.Count,
			}:
			case <-ctx.Done():
				return
			}
		}
	}()

	return ret, nil
}
