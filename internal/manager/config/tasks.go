package config

type ScanMetadataOptions struct {
	// Forces a rescan on files even if they have not changed
	Rescan bool `json:"rescan"`
	// Infer unset VR metadata from explicit tags in video filenames
	InferVRMetadata bool `json:"inferVRMetadata"`
	// Generate scene covers during scan
	ScanGenerateCovers bool `json:"scanGenerateCovers"`
	// Generate previews during scan
	ScanGeneratePreviews bool `json:"scanGeneratePreviews"`
	// Generate image previews during scan
	ScanGenerateImagePreviews bool `json:"scanGenerateImagePreviews"`
	// Generate sprites during scan
	ScanGenerateSprites bool `json:"scanGenerateSprites"`
	// Generate video phashes during scan
	ScanGeneratePhashes bool `json:"scanGeneratePhashes"`
	// Generate image phashes during scan
	ScanGenerateImagePhashes bool `json:"scanGenerateImagePhashes"`
	// Generate image thumbnails during scan
	ScanGenerateThumbnails bool `json:"scanGenerateThumbnails"`
	// Generate image thumbnails during scan
	ScanGenerateClipPreviews bool `json:"scanGenerateClipPreviews"`
}

type AutoTagMetadataOptions struct {
	LongestMatchOnly bool `json:"longest_match_only"`
	// Also match aliases of performers. Implies LongestMatchOnly.
	UsePerformerAliases bool `json:"use_performer_aliases"`
	// Set the date in the name of a file, if it has none yet
	SetDate bool `json:"set_date"`
	// IDs of performers to tag files with, or "*" for all
	Performers []string `json:"performers"`
	// IDs of studios to tag files with, or "*" for all
	Studios []string `json:"studios"`
	// IDs of tags to tag files with, or "*" for all
	Tags []string `json:"tags"`
}
