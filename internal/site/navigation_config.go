package site

import (
	"fmt"
	"strings"

	"github.com/kumbuka-me/kumbuka/pkg/navigation"
)

// NavigationEntry defines one explicit static-site navigation page or section.
type NavigationEntry struct {
	// Title overrides the page title or labels a section without a page.
	Title string `toml:"title"`
	// Page is a Markdown filename relative to the configured source directory.
	Page string `toml:"page"`
	// Children contains optional nested entries, independent of filesystem hierarchy.
	Children []NavigationEntry `toml:"children"`
}

// validNavigationPath reports whether a source-relative path is canonical.
func validNavigationPath(route string) bool {
	if route == "" || route != strings.TrimSpace(route) {
		return false
	}
	for _, segment := range strings.Split(route, "/") {
		if !validNavigationSegment(segment) {
			return false
		}
	}
	return true
}

// validNavigationSegment reports whether a path component is canonical and unambiguous.
func validNavigationSegment(segment string) bool {
	if segment == "" || segment == "." || segment == ".." {
		return false
	}
	return segment == strings.TrimSpace(segment) && !strings.ContainsAny(segment, `/\`)
}

// validateNavigation checks explicit navigation entries and unique document references.
func validateNavigation(entries []NavigationEntry) error {
	seen := make(map[string]bool)
	return validateNavigationEntries(entries, "navigation", seen)
}

// validateNavigationEntries validates page and section entries recursively.
func validateNavigationEntries(entries []NavigationEntry, location string, seen map[string]bool) error {
	for index, entry := range entries {
		at := fmt.Sprintf("%s[%d]", location, index)
		if entry.Title != strings.TrimSpace(entry.Title) {
			return fmt.Errorf("%s.title must not contain surrounding whitespace", at)
		}
		if entry.Page == "" {
			if entry.Title == "" || len(entry.Children) == 0 {
				return fmt.Errorf("%s must have a page or a titled section with children", at)
			}
		} else {
			if !validNavigationPath(entry.Page) || !strings.HasSuffix(entry.Page, ".md") {
				return fmt.Errorf("%s.page must be a canonical relative Markdown filename ending in .md", at)
			}
			if seen[entry.Page] {
				return fmt.Errorf("%s.page duplicates %q", at, entry.Page)
			}
			seen[entry.Page] = true
		}
		if err := validateNavigationEntries(entry.Children, at+".children", seen); err != nil {
			return err
		}
	}
	return nil
}

// resolveNavigation builds explicit cross-directory groups, or the default filesystem tree.
func resolveNavigation(entries []NavigationEntry, pages []sourcePage) ([]navigation.Node, error) {
	if len(entries) == 0 {
		return navigation.Build(buildNavigationPages(pages), navigation.Options{}), nil
	}

	available := make(map[string]sourcePage, len(pages))
	for _, page := range pages {
		available[page.SourcePath] = page
	}
	return resolveNavigationEntries(entries, available, "navigation", "")
}

// resolveNavigationEntries constructs navigation nodes with stable section-only identities.
func resolveNavigationEntries(entries []NavigationEntry, available map[string]sourcePage, location, sectionID string) ([]navigation.Node, error) {
	result := make([]navigation.Node, 0, len(entries))
	for index, entry := range entries {
		at := fmt.Sprintf("%s[%d]", location, index)
		id := fmt.Sprintf("%s/%d", sectionID, index)
		children, err := resolveNavigationEntries(entry.Children, available, at+".children", id)
		if err != nil {
			return nil, err
		}

		node := navigation.Node{
			Title:    entry.Title,
			Slug:     "__kumbuka_navigation_section__" + id,
			Root:     location == "navigation",
			Children: children,
		}
		if entry.Page != "" {
			page, found := available[entry.Page]
			if !found {
				return nil, fmt.Errorf("%s.page refers to missing Markdown file %q", at, entry.Page)
			}
			node.Page = true
			node.Slug = page.Route
			if node.Title == "" {
				node.Title = page.Title
			}
		}
		if node.Page {
			node.PageCount = 1
		}
		for _, child := range children {
			node.PageCount += child.PageCount
		}
		result = append(result, node)
	}
	return result, nil
}

// activateNavigation copies the tree while marking the viewed page and its ancestors.
func activateNavigation(nodes []navigation.Node, route string) []navigation.Node {
	active := make([]navigation.Node, len(nodes))
	for index, node := range nodes {
		node.Children = activateNavigation(node.Children, route)
		node.Active = node.Page && node.Slug == route
		node.ContainsActive = node.Active
		for _, child := range node.Children {
			if child.ContainsActive {
				node.ContainsActive = true
			}
		}
		node.Open = node.ContainsActive && len(node.Children) > 0
		active[index] = node
	}
	return active
}
