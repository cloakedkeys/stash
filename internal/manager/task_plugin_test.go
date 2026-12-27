package manager

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/plugin"
	"github.com/stashapp/stash/pkg/session"
	"github.com/stretchr/testify/require"
)

func TestPluginTaskResult(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "example.yml"), []byte(`name: Example
interface: js
exec:
  - example.js
`), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "example.js"), []byte(`
input.Args.fail ? { Error: "could not save" } : { Output: "saved" };
`), 0644))

	cfg := config.InitializeEmpty()
	cfg.SetString(config.PluginsPath, dir)
	cfg.SetSessionStoreKey("0123456789abcdef0123456789abcdef")
	cache := plugin.NewCache(cfg)
	cache.RegisterSessionStore(session.NewStore(cfg, nil, nil))
	cache.ReloadPlugins()
	manager := &Manager{JobManager: job.NewManager(), PluginCache: cache}
	defer manager.JobManager.Stop()
	sub := manager.JobManager.Subscribe(t.Context())

	for _, want := range []job.Status{job.StatusFailed, job.StatusFinished} {
		t.Run(string(want), func(t *testing.T) {
			args := plugin.OperationInput{"fail": want == job.StatusFailed}
			id := manager.RunPluginTask(t.Context(), "example", nil, nil, args)
			select {
			case result := <-sub.RemovedJob:
				require.Equal(t, id, result.ID)
				require.Equal(t, want, result.Status)
				if want == job.StatusFailed {
					require.NotNil(t, result.Error)
					require.Contains(t, *result.Error, "example")
				} else {
					require.Nil(t, result.Error)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("plugin task did not finish")
			}
		})
	}
}

// Such as when the program isn't installed. There's no result then.
func TestPluginTaskCannotStart(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "example.yml"), []byte(`name: Example
interface: raw
exec:
  - no-such-program-for-this-test
`), 0644))

	cfg := config.InitializeEmpty()
	cfg.SetString(config.PluginsPath, dir)
	cfg.SetSessionStoreKey("0123456789abcdef0123456789abcdef")
	cache := plugin.NewCache(cfg)
	cache.RegisterSessionStore(session.NewStore(cfg, nil, nil))
	cache.ReloadPlugins()
	manager := &Manager{JobManager: job.NewManager(), PluginCache: cache}
	defer manager.JobManager.Stop()

	errors := cache.SubscribeErrors(t.Context())
	manager.RunPluginTask(t.Context(), "example", nil, nil, nil)
	select {
	case e := <-errors:
		require.Equal(t, "Example", e.PluginName)
		require.NotEmpty(t, e.Message)
	case <-time.After(5 * time.Second):
		t.Fatal("the error wasn't reported")
	}
}
