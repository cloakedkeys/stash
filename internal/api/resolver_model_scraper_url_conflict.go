package api

import (
	"context"
	"slices"

	"github.com/stashapp/stash/pkg/pkg"
	"github.com/stashapp/stash/pkg/scraper"
)

// scraperPackagesByID maps each scraper ID to the installed package containing
// its definition file, with the IDs of the other scrapers in that package
func scraperPackagesByID(ctx context.Context) (map[string]*ScraperURLConflictPackage, error) {
	pm, err := getPackageManager(PackageTypeScraper)
	if err != nil {
		return nil, err
	}

	installed, err := pm.ListInstalled(ctx)
	if err != nil {
		return nil, err
	}

	return indexScraperPackages(installed), nil
}

func indexScraperPackages(installed pkg.LocalPackageIndex) map[string]*ScraperURLConflictPackage {
	ret := make(map[string]*ScraperURLConflictPackage)
	for _, manifest := range installed {
		var ids []string
		for _, f := range manifest.Files {
			if id, ok := scraper.IDFromFile(f); ok {
				ids = append(ids, id)
			}
		}

		p := manifestToPackage(manifest)
		for _, id := range ids {
			if _, ambiguous := ret[id]; ambiguous {
				// Never offer to remove a package if several provide this scraper ID.
				ret[id] = nil
				continue
			}
			ret[id] = &ScraperURLConflictPackage{
				Package:           p,
				SiblingScraperIds: slices.DeleteFunc(slices.Clone(ids), func(o string) bool { return o == id }),
			}
		}
	}

	return ret
}

func urlConflictSide(s scraper.URLPatternSource, packages map[string]*ScraperURLConflictPackage) *ScraperURLConflictSide {
	return &ScraperURLConflictSide{
		ScraperID:   s.ScraperID,
		ScraperName: s.ScraperName,
		Pattern:     s.Pattern,
		Package:     packages[s.ScraperID],
	}
}
