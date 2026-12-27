package api

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/database"
	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/scraper"
	"github.com/stashapp/stash/pkg/session"
	"golang.org/x/text/collate"
)

func (r *queryResolver) Configuration(ctx context.Context) (*ConfigResult, error) {
	ret := makeConfigResult()

	ui, err := r.getUIConfig(ctx)
	if err != nil {
		return nil, err
	}
	ret.UI = ui

	if !currentUserIsAdmin(ctx) {
		redactConfig(ret)
	}

	// where the library is stored would show folders outside the limit
	if models.LibraryLimitFromContext(ctx) != nil {
		ret.General.Stashes = []*config.StashConfig{}
	}

	return ret, nil
}

func currentUserIsAdmin(ctx context.Context) bool {
	// there is no current user when no credentials are required
	u := session.GetCurrentUser(ctx)
	return u == nil || u.Roles.HasRole(models.RoleEnumAdmin)
}

// redactConfig removes credentials and the layout of the server from the
// settings, leaving what the interface needs to work for other accounts.
func redactConfig(c *ConfigResult) {
	g := c.General
	g.DatabasePath = ""
	g.BackupDirectoryPath = ""
	g.DeleteTrashPath = ""
	g.StoryDownloadPath = ""
	g.GeneratedPath = ""
	g.MetadataPath = ""
	g.ConfigFilePath = ""
	g.ScrapersPath = ""
	g.PluginsPath = ""
	g.CachePath = ""
	g.BlobsPath = ""
	g.FfmpegPath = ""
	g.FfprobePath = ""
	g.PythonPath = ""
	g.LogFile = nil
	g.CustomPerformerImageLocation = nil

	stashBoxes := make([]*models.StashBox, len(g.StashBoxes))
	for i, box := range g.StashBoxes {
		redacted := *box
		redacted.APIKey = ""
		stashBoxes[i] = &redacted
	}
	g.StashBoxes = stashBoxes

	empty := ""
	c.Interface.HandyKey = &empty
	c.Scraping.ScraperCDPPath = &empty
	c.Dlna.WhitelistedIPs = []string{}
}

func (r *queryResolver) Directory(ctx context.Context, path, locale *string) (*Directory, error) {

	directory := &Directory{}
	var err error

	col := newCollator(locale, collate.IgnoreCase, collate.Numeric)

	var dirPath = ""
	if path != nil {
		dirPath = strings.Trim(*path, "\"")
	}
	currentDir := getDir(dirPath)
	directories, err := listDir(col, currentDir)
	if err != nil {
		return directory, err
	}

	directory.Path = currentDir
	directory.Parent = getParent(currentDir)
	directory.Directories = directories

	return directory, err
}

func getDir(path string) string {
	if path == "" {
		path = fsutil.GetHomeDirectory()
	}

	return path
}

func getParent(path string) *string {
	isRoot := path == "/"
	if isRoot {
		return nil
	} else {
		parentPath := filepath.Clean(path + "/..")
		return &parentPath
	}
}

func makeConfigResult() *ConfigResult {
	return &ConfigResult{
		General:   makeConfigGeneralResult(),
		Interface: makeConfigInterfaceResult(),
		Dlna:      makeConfigDLNAResult(),
		Scraping:  makeConfigScrapingResult(),
		Defaults:  makeConfigDefaultsResult(),
	}
}

func makeConfigGeneralResult() *ConfigGeneralResult {
	config := config.GetInstance()
	logFile := config.GetLogFile()

	maxTranscodeSize := config.GetMaxTranscodeSize()
	maxStreamingTranscodeSize := config.GetMaxStreamingTranscodeSize()

	customPerformerImageLocation := config.GetCustomPerformerImageLocation()

	return &ConfigGeneralResult{
		Stashes:                        config.GetStashPaths(),
		DatabasePath:                   database.RedactPath(config.GetDatabasePath()),
		BackupDirectoryPath:            config.GetBackupDirectoryPath(),
		ScheduledBackupHours:           config.GetScheduledBackupHours(),
		BackupBeforePlugins:            config.GetBackupBeforePlugins(),
		AutomaticBackupKeep:            config.GetAutomaticBackupKeep(),
		DeleteTrashPath:                config.GetDeleteTrashPath(),
		GeneratedPath:                  config.GetGeneratedPath(),
		MetadataPath:                   config.GetMetadataPath(),
		ConfigFilePath:                 config.GetConfigFile(),
		ScrapersPath:                   config.GetScrapersPath(),
		PluginsPath:                    config.GetPluginsPath(),
		CachePath:                      config.GetCachePath(),
		BlobsPath:                      config.GetBlobsPath(),
		BlobsStorage:                   config.GetBlobsStorage(),
		FfmpegPath:                     config.GetFFMpegPath(),
		FfprobePath:                    config.GetFFProbePath(),
		CalculateMd5:                   config.IsCalculateMD5(),
		VideoFileNamingAlgorithm:       config.GetVideoFileNamingAlgorithm(),
		GenerationThreads:              config.GetGenerationThreads(),
		ParallelTasks:                  config.GetParallelTasks(),
		UseCustomSpriteInterval:        config.GetUseCustomSpriteInterval(),
		SpriteInterval:                 config.GetSpriteInterval(),
		SpriteScreenshotSize:           config.GetSpriteScreenshotSize(),
		MinimumSprites:                 config.GetMinimumSprites(),
		MaximumSprites:                 config.GetMaximumSprites(),
		PreviewAudio:                   config.GetPreviewAudio(),
		PreviewSegments:                config.GetPreviewSegments(),
		PreviewSegmentDuration:         config.GetPreviewSegmentDuration(),
		MaxMarkerPreviewDuration:       config.GetMaxMarkerPreviewDuration(),
		DefaultMarkerPreviewDuration:   config.GetDefaultMarkerPreviewDuration(),
		PreviewExcludeStart:            config.GetPreviewExcludeStart(),
		PreviewExcludeEnd:              config.GetPreviewExcludeEnd(),
		PreviewPreset:                  config.GetPreviewPreset(),
		PreviewCodec:                   config.GetPreviewCodec(),
		TranscodeCodec:                 config.GetTranscodeCodec(),
		AvailableVideoCodecs:           manager.SupportedGeneratedVideoCodecs(),
		TranscodeHardwareAcceleration:  config.GetTranscodeHardwareAcceleration(),
		GenerationHardwareAcceleration: config.GetGenerationHardwareAcceleration(),
		MaxTranscodeSize:               &maxTranscodeSize,
		MaxStreamingTranscodeSize:      &maxStreamingTranscodeSize,
		WriteImageThumbnails:           config.IsWriteImageThumbnails(),
		CreateImageClipsFromVideos:     config.IsCreateImageClipsFromVideos(),
		GalleryCoverRegex:              config.GetGalleryCoverRegex(),
		APIKey:                         "",
		Username:                       nil,
		Password:                       nil,
		GuestAccountEnabled:            config.GetGuestUserEnabled(),
		MaxSessionAge:                  config.GetMaxSessionAge(),
		LogFile:                        &logFile,
		LogOut:                         config.GetLogOut(),
		LogLevel:                       config.GetLogLevel(),
		LogAccess:                      config.GetLogAccess(),
		LogFileMaxSize:                 config.GetLogFileMaxSize(),
		VideoExtensions:                config.GetVideoExtensions(),
		MaxUploadSize:                  config.GetMaxUploadSize(),
		AudioExtensions:                config.GetAudioExtensions(),
		StoryExtensions:                config.GetStoryExtensions(),
		StoryDownloadPath:              config.GetStoryDownloadPath(),
		ImageExtensions:                config.GetImageExtensions(),
		GalleryExtensions:              config.GetGalleryExtensions(),
		CreateGalleriesFromFolders:     config.GetCreateGalleriesFromFolders(),
		Excludes:                       config.GetExcludes(),
		ImageExcludes:                  config.GetImageExcludes(),
		CustomPerformerImageLocation:   &customPerformerImageLocation,
		StashBoxes:                     config.GetStashBoxes(),
		PythonPath:                     config.GetPythonPath(),
		TranscodeSkipCodecs:            config.GetTranscodeSkipCodecs(),
		TranscodeInputArgs:             config.GetTranscodeInputArgs(),
		TranscodeOutputArgs:            config.GetTranscodeOutputArgs(),
		LiveTranscodeInputArgs:         config.GetLiveTranscodeInputArgs(),
		LiveTranscodeOutputArgs:        config.GetLiveTranscodeOutputArgs(),
		DrawFunscriptHeatmapRange:      config.GetDrawFunscriptHeatmapRange(),
		GenerateMarkersOnSave:          config.GetGenerateMarkersOnSave(),
		FlatVRPreviews:                 config.GetFlatVRPreviews(),
		ScraperPackageSources:          config.GetScraperPackageSources(),
		PluginPackageSources:           config.GetPluginPackageSources(),
	}
}

func makeConfigInterfaceResult() *ConfigInterfaceResult {
	disableCustomizationsOverridden := config.GetInstance().HasOverride(config.DisableCustomizations)
	config := config.GetInstance()
	menuItems := config.GetMenuItems()
	soundOnPreview := config.GetSoundOnPreview()
	wallShowTitle := config.GetWallShowTitle()
	showScrubber := config.GetShowScrubber()
	wallPlayback := config.GetWallPlayback()
	noBrowser := config.GetNoBrowser()
	notificationsEnabled := config.GetNotificationsEnabled()
	maximumLoopDuration := config.GetMaximumLoopDuration()
	autostartVideo := config.GetAutostartVideo()
	autostartVideoOnPlaySelected := config.GetAutostartVideoOnPlaySelected()
	continuePlaylistDefault := config.GetContinuePlaylistDefault()
	loopPlaylistDefault := config.GetLoopPlaylistDefault()
	showStudioAsText := config.GetShowStudioAsText()
	css := config.GetCSS()
	cssEnabled := config.GetCSSEnabled()
	javascript := config.GetJavascript()
	javascriptEnabled := config.GetJavascriptEnabled()
	customLocales := config.GetCustomLocales()
	customLocalesEnabled := config.GetCustomLocalesEnabled()
	disableCustomizations := config.GetDisableCustomizations()
	language := config.GetLanguage()
	handyKey := config.GetHandyKey()
	scriptOffset := config.GetFunscriptOffset()
	useStashHostedFunscript := config.GetUseStashHostedFunscript()
	imageLightboxOptions := config.GetImageLightboxOptions()
	disableDropdownCreate := config.GetDisableDropdownCreate()

	return &ConfigInterfaceResult{
		SfwContentMode:               config.GetSFWContentMode(),
		MenuItems:                    menuItems,
		SoundOnPreview:               &soundOnPreview,
		WallShowTitle:                &wallShowTitle,
		WallPlayback:                 &wallPlayback,
		ShowScrubber:                 &showScrubber,
		MaximumLoopDuration:          &maximumLoopDuration,
		NoBrowser:                    &noBrowser,
		NotificationsEnabled:         &notificationsEnabled,
		AutostartVideo:               &autostartVideo,
		ShowStudioAsText:             &showStudioAsText,
		AutostartVideoOnPlaySelected: &autostartVideoOnPlaySelected,
		ContinuePlaylistDefault:      &continuePlaylistDefault,
		LoopPlaylistDefault:          &loopPlaylistDefault,
		CSS:                          &css,
		CSSEnabled:                   &cssEnabled,
		Javascript:                   &javascript,
		JavascriptEnabled:            &javascriptEnabled,
		CustomLocales:                &customLocales,
		CustomLocalesEnabled:         &customLocalesEnabled,
		DisableCustomizations:        &disableCustomizations,
		Language:                     &language,

		ImageLightbox: &imageLightboxOptions,

		DisableDropdownCreate: disableDropdownCreate,

		HandyKey:                &handyKey,
		FunscriptOffset:         &scriptOffset,
		UseStashHostedFunscript: &useStashHostedFunscript,

		DisableCustomizationsOverridden: disableCustomizationsOverridden,
	}
}

func makeConfigDLNAResult() *ConfigDLNAResult {
	config := config.GetInstance()

	return &ConfigDLNAResult{
		ServerName:     config.GetDLNAServerName(),
		Enabled:        config.GetDLNADefaultEnabled(),
		Port:           config.GetDLNAPort(),
		WhitelistedIPs: config.GetDLNADefaultIPWhitelist(),
		Interfaces:     config.GetDLNAInterfaces(),
		VideoSortOrder: config.GetVideoSortOrder(),
	}
}

func makeConfigScrapingResult() *ConfigScrapingResult {
	config := config.GetInstance()

	scraperUserAgent := config.GetScraperUserAgent()
	scraperCDPPath := config.GetScraperCDPPath()

	return &ConfigScrapingResult{
		ScraperUserAgent:   &scraperUserAgent,
		ScraperCertCheck:   config.GetScraperCertCheck(),
		ScraperCDPPath:     &scraperCDPPath,
		ExcludeTagPatterns: config.GetScraperExcludeTagPatterns(),
	}
}

func makeConfigDefaultsResult() *ConfigDefaultSettingsResult {
	config := config.GetInstance()
	deleteFileDefault := config.GetDeleteFileDefault()
	deleteGeneratedDefault := config.GetDeleteGeneratedDefault()

	return &ConfigDefaultSettingsResult{
		Identify:        config.GetDefaultIdentifySettings(),
		Scan:            config.GetDefaultScanSettings(),
		AutoTag:         config.GetDefaultAutoTagSettings(),
		Generate:        config.GetDefaultGenerateSettings(),
		DeleteFile:      &deleteFileDefault,
		DeleteGenerated: &deleteGeneratedDefault,
	}
}

func (r *queryResolver) ValidateStashBoxCredentials(ctx context.Context, input config.StashBoxInput) (*StashBoxValidationResult, error) {
	box := models.StashBox{Endpoint: input.Endpoint, APIKey: input.APIKey}
	client := r.newStashBoxClient(box)

	user, err := client.GetUser(ctx)

	valid := user != nil && user.Me != nil
	var status string
	if valid {
		status = fmt.Sprintf("Successfully authenticated as %s", user.Me.Name)
	} else {
		errorStr := strings.ToLower(err.Error())
		switch {
		case strings.Contains(errorStr, "doctype"):
			// Index file returned rather than graphql
			status = "Invalid endpoint"
		case strings.Contains(errorStr, "request failed"):
			status = "No response from server"
		case strings.Contains(errorStr, "invalid character") ||
			strings.Contains(errorStr, "illegal base64 data") ||
			strings.Contains(errorStr, "unexpected end of json input") ||
			strings.Contains(errorStr, "token contains an invalid number of segments"):
			status = "Malformed API key."
		case strings.Contains(errorStr, "signature is invalid"):
			status = "Invalid or expired API key."
		default:
			status = fmt.Sprintf("Unknown error: %s", err)
		}
	}

	result := StashBoxValidationResult{
		Valid:  valid,
		Status: status,
	}

	return &result, nil
}

func (r *queryResolver) ValidateCDPPath(ctx context.Context, path *string) (*CDPValidationResult, error) {
	cdpPath := config.GetInstance().GetScraperCDPPath()
	if path != nil {
		cdpPath = *path
	}

	status, err := scraper.ValidateCDPPath(ctx, cdpPath)
	if err != nil {
		return &CDPValidationResult{
			Valid:  false,
			Status: err.Error(),
		}, nil
	}
	return &CDPValidationResult{
		Valid:  true,
		Status: status,
	}, nil
}

func (r *queryResolver) PendingStashBoxFingerprintCount(ctx context.Context, stashBoxEndpoint string) (ret int, err error) {
	b, err := resolveStashBox(nil, &stashBoxEndpoint)
	if err != nil {
		return 0, err
	}

	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		ret, err = r.repository.Scene.CountPendingFingerprintSubmissions(ctx, b.Endpoint)
		return err
	}); err != nil {
		return 0, err
	}

	return ret, nil
}
