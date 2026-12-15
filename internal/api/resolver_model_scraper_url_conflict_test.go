package api

import (
	"slices"
	"testing"

	"github.com/stashapp/stash/pkg/pkg"
)

func TestIndexScraperPackages(t *testing.T) {
	bundle := pkg.Manifest{ID: "bundle", Files: []string{"one.yml", "sub/two.yml", "helper.py"}}
	installed := pkg.LocalPackageIndex{bundle.PackageSpecInput(): bundle}
	index := indexScraperPackages(installed)
	one := index["one"]
	if one == nil || one.Package.PackageID != "bundle" || !slices.Equal(one.SiblingScraperIds, []string{"two"}) {
		t.Fatalf("incorrect package or sibling for one: %+v", one)
	}
	if len(index) != 2 {
		t.Fatalf("expected two scraper definitions, got %d", len(index))
	}

	other := pkg.Manifest{ID: "other", Files: []string{"one.yml"}}
	installed[other.PackageSpecInput()] = other
	index = indexScraperPackages(installed)
	if index["one"] != nil || index["two"] == nil {
		t.Fatal("ambiguous scraper must not offer a package to uninstall")
	}
}
