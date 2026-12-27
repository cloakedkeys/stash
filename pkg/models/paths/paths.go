// Package paths provides functions to return paths to various resources.
package paths

import (
	"os"
	"path/filepath"

	"github.com/stashapp/stash/pkg/fsutil"
)

type Paths struct {
	Generated *generatedPaths

	Scene        *scenePaths
	SceneMarkers *sceneMarkerPaths
	Blobs        string
}

func NewPaths(generatedPath string, blobsPath string) Paths {
	p := Paths{}
	p.Generated = newGeneratedPaths(generatedPath)

	p.Scene = newScenePaths(p)
	p.SceneMarkers = newSceneMarkerPaths(p)
	p.Blobs = blobsPath

	return p
}

func GetStashHomeDirectory() string {
	return filepath.Join(fsutil.GetHomeDirectory(), ".stash")
}

// GetStashXDGDirectory returns the directory for stash in the user's directory
// for configuration files. It's empty unless XDG_CONFIG_HOME is set. A relative
// path is ignored, as the specification says.
func GetStashXDGDirectory() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) {
		return ""
	}

	return filepath.Join(dir, "stash")
}

// GetNewStashDirectory returns the directory which a new installation uses
// unless another one is chosen.
func GetNewStashDirectory() string {
	if dir := GetStashXDGDirectory(); dir != "" {
		return dir
	}

	return GetStashHomeDirectory()
}

func GetDefaultDatabaseFilePath() string {
	return filepath.Join(GetStashHomeDirectory(), "stash-go.sqlite")
}
