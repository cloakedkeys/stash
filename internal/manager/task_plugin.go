package manager

import (
	"context"
	"fmt"

	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/plugin"
)

func (s *Manager) RunPluginTask(
	ctx context.Context,
	pluginID string,
	taskName *string,
	description *string,
	args plugin.OperationInput,
) int {
	j := job.MakeJobExec(func(jobCtx context.Context, progress *job.Progress) error {
		pluginProgress := make(chan float64)
		task, err := s.PluginCache.CreateTask(ctx, pluginID, taskName, args, pluginProgress)
		if err != nil {
			s.PluginCache.ReportError(pluginID, err.Error())
			return fmt.Errorf("error creating plugin task: %w", err)
		}

		err = task.Start()
		if err != nil {
			s.PluginCache.ReportError(pluginID, err.Error())
			return fmt.Errorf("error running plugin task: %w", err)
		}

		done := make(chan struct{})
		go func() {
			defer close(done)
			task.Wait()
		}()

		for {
			select {
			case <-done:
				if jobCtx.Err() != nil {
					return nil
				}
				output := task.GetResult()
				switch {
				case output == nil:
					logger.Debug("Plugin returned no result")
				case output.Error != nil:
					// Keep plugin output in the log, out of the shared job list.
					logger.Errorf("Plugin %s returned error: %s", pluginID, *output.Error)
					s.PluginCache.ReportError(pluginID, *output.Error)
					return fmt.Errorf("plugin %s failed, see the log for details", pluginID)
				case output.Output != nil:
					logger.Debugf("Plugin returned: %v", output.Output)
				}
				return nil
			case p := <-pluginProgress:
				progress.SetPercent(p)
			case <-jobCtx.Done():
				if err := task.Stop(); err != nil {
					logger.Errorf("Error stopping plugin operation: %s", err.Error())
				}
				return nil
			}
		}
	})

	displayName := pluginID
	if taskName != nil {
		displayName = *taskName
	}
	if description != nil {
		displayName = *description
	}
	return s.JobManager.Add(ctx, fmt.Sprintf("Running plugin task: %s", displayName), j)
}
