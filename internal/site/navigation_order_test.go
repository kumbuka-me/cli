package site

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kumbuka-me/kumbuka/pkg/navigation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestYAMLNavigationSupportsExplicitPagesAndChildren verifies YAML page-linked sections.
func TestYAMLNavigationSupportsExplicitPagesAndChildren(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "site.yaml")
	require.NoError(t, os.WriteFile(file, []byte(`nav:
  - page: plugins/overview.md
    title: Plugins
    children:
      - SDK: plugins-new/development/sdk.md
  - configuration.md
`), 0o600))
	cfg, err := LoadConfig(file, true)
	require.NoError(t, err)
	assert.Equal(t, []NavigationEntry{
		{Page: "plugins/overview.md", Title: "Plugins", Children: []NavigationEntry{{Title: "SDK", Page: "plugins-new/development/sdk.md"}}},
		{Page: "configuration.md"},
	}, cfg.Navigation)
}

// TestYAMLNavigationRejectsMalformedEntries verifies errors for invalid inline syntax.
func TestYAMLNavigationRejectsMalformedEntries(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "site.yaml")
	require.NoError(t, os.WriteFile(file, []byte(`nav:
  - Plugins:
      unexpected: map
`), 0o600))
	_, err := LoadConfig(file, true)
	require.ErrorContains(t, err, "navigation")
}

// TestNavigationConfigReadsNestedEntries verifies legacy TOML arrays of tables.
func TestNavigationConfigReadsNestedEntries(t *testing.T) {
	t.Parallel()
	filename := filepath.Join(t.TempDir(), "site.toml")
	require.NoError(t, os.WriteFile(filename, []byte(`[[navigation]]
page = "configs/configuration.md"
title = "Configs"

[[navigation]]
title = "Plugins"

[[navigation.children]]
page = "plugins/overview.md"

[[navigation.children]]
title = "Development"

[[navigation.children.children]]
page = "plugins/development/sdk.md"
title = "SDK guide"
`), 0o600))

	cfg, err := LoadConfig(filename, true)
	require.NoError(t, err)
	assert.Equal(t, []NavigationEntry{
		{Page: "configs/configuration.md", Title: "Configs"},
		{Title: "Plugins", Children: []NavigationEntry{
			{Page: "plugins/overview.md"},
			{Title: "Development", Children: []NavigationEntry{{Page: "plugins/development/sdk.md", Title: "SDK guide"}}},
		}},
	}, cfg.Navigation)
}

// TestNavigationRejectsInvalidEntries checks filenames, duplicate references, and empty sections.
func TestNavigationRejectsInvalidEntries(t *testing.T) {
	t.Parallel()
	for name, entries := range map[string][]NavigationEntry{
		"empty entry":       {{}},
		"untitled section":  {{Children: []NavigationEntry{{Page: "a.md"}}}},
		"empty section":     {{Title: "Empty"}},
		"absolute path":     {{Page: "/docs/a.md"}},
		"parent traversal":  {{Page: "docs/../a.md"}},
		"dot component":     {{Page: "docs/./a.md"}},
		"empty component":   {{Page: "docs//a.md"}},
		"backslash path":    {{Page: `docs\a.md`}},
		"missing extension": {{Page: "docs/a"}},
		"wrong extension":   {{Page: "docs/a.txt"}},
		"blank title":       {{Title: " ", Children: []NavigationEntry{{Page: "a.md"}}}},
		"spaced title":      {{Page: "a.md", Title: " Title "}},
		"duplicate file": {
			{Page: "docs/a.md"},
			{Title: "Elsewhere", Children: []NavigationEntry{{Page: "docs/a.md"}}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg := DefaultConfig()
			cfg.Navigation = entries
			assert.ErrorContains(t, validateConfigValues(cfg), "navigation[")
		})
	}
}

// TestNavigationRejectsLegacyFormat ensures obsolete map keys cannot silently pass.
func TestNavigationRejectsLegacyFormat(t *testing.T) {
	t.Parallel()
	filename := filepath.Join(t.TempDir(), "site.toml")
	require.NoError(t, os.WriteFile(filename, []byte(`[navigation]
"/" = ["guides"]
`), 0o600))
	_, err := LoadConfig(filename, true)
	require.Error(t, err)
}

// TestNavigationRejectsMissingPages reports exact missing filename and entry location.
func TestNavigationRejectsMissingPages(t *testing.T) {
	t.Parallel()
	cfg := navigationTestConfig(t)
	cfg.Navigation = []NavigationEntry{{Title: "Guides", Children: []NavigationEntry{{Page: "guides/missing.md"}}}}
	_, err := planBuild(cfg)
	require.ErrorContains(t, err, `navigation[0].children[0].page refers to missing Markdown file "guides/missing.md"`)
}

// TestNavigationPreservesExplicitHierarchy verifies cross-directory sections, labels, and order.
func TestNavigationPreservesExplicitHierarchy(t *testing.T) {
	t.Parallel()
	cfg := navigationTestConfig(t)
	cfg.Navigation = []NavigationEntry{
		{Title: "Plugins", Children: []NavigationEntry{
			{Page: "plugins/overview.md"},
			{Title: "Development", Children: []NavigationEntry{
				{Page: "plugins/development/architecture.md"},
				{Page: "plugins-new/development/sdk.md", Title: "SDK guide"},
			}},
		}},
		{Page: "configs/configuration.md", Title: "Configs"},
	}

	plan, err := planBuild(cfg)
	require.NoError(t, err)
	require.Len(t, plan.navigationTree, 2)
	plugins := plan.navigationTree[0]
	assert.Equal(t, "Plugins", plugins.Title)
	assert.False(t, plugins.Page)
	assert.Equal(t, 3, plugins.PageCount)
	require.Len(t, plugins.Children, 2)
	assert.Equal(t, "Overview", plugins.Children[0].Title)
	assert.Equal(t, "plugins/overview", plugins.Children[0].Slug)
	require.Len(t, plugins.Children[1].Children, 2)
	assert.Equal(t, "plugins/development/architecture", plugins.Children[1].Children[0].Slug)
	assert.Equal(t, "SDK guide", plugins.Children[1].Children[1].Title)
	assert.Equal(t, "plugins-new/development/sdk", plugins.Children[1].Children[1].Slug)
	assert.Equal(t, "Configs", plan.navigationTree[1].Title)
	assert.Equal(t, "configs/configuration", plan.navigationTree[1].Slug)
	assert.True(t, plan.navigationTree[1].Page)

	active := activateNavigation(plan.navigationTree, "plugins-new/development/sdk")
	assert.True(t, active[0].ContainsActive)
	assert.True(t, active[0].Open)
	assert.True(t, active[0].Children[1].ContainsActive)
	assert.True(t, active[0].Children[1].Open)
	assert.True(t, active[0].Children[1].Children[1].Active)
	assert.False(t, active[1].Active)
	assert.False(t, plan.navigationTree[0].ContainsActive, "base tree must remain immutable")
}

// TestNavigationPageCanHaveChildren permits document-linked sections.
func TestNavigationPageCanHaveChildren(t *testing.T) {
	t.Parallel()
	cfg := navigationTestConfig(t)
	cfg.Navigation = []NavigationEntry{{Page: "plugins/overview.md", Title: "Plugins", Children: []NavigationEntry{{Page: "plugins-new/development/sdk.md"}}}}
	plan, err := planBuild(cfg)
	require.NoError(t, err)
	assert.True(t, plan.navigationTree[0].Page)
	assert.Equal(t, "Plugins", plan.navigationTree[0].Title)
	require.Len(t, navigation.Children(plan.navigationTree, "plugins/overview"), 1)
}

// TestNavigationUnlistedPagesStayAccessible verifies explicit navigation omits unlisted documents only from the menu.
func TestNavigationUnlistedPagesStayAccessible(t *testing.T) {
	t.Parallel()
	cfg := navigationTestConfig(t)
	cfg.SiteURL = "https://example.test/docs/"
	cfg.Navigation = []NavigationEntry{
		{Title: "Plugins", Children: []NavigationEntry{{Page: "plugins-new/development/sdk.md", Title: "SDK guide"}}},
		{Page: "configs/configuration.md", Title: "Configs"},
	}
	builder := newBuilder(staticAssets)
	builder.renderer = testMarkdownRenderer(t)
	_, err := builder.build(context.Background(), cfg)
	require.NoError(t, err)

	for _, file := range []string{"index.html", "configs/configuration/index.html", "plugins/overview/index.html", "search/index.html", "404.html"} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			content, err := os.ReadFile(filepath.Join(cfg.OutputDir, filepath.FromSlash(file)))
			require.NoError(t, err)
			markup := navigationMarkup(t, string(content), `<nav data-navigation data-navigation-remember="false">`)
			assert.Contains(t, markup, "Plugins")
			assert.Contains(t, markup, ">Configs</span>")
			assert.Contains(t, markup, "SDK guide")
			assert.NotContains(t, markup, `href="/docs/plugins/overview/"`)
			assert.Less(t, strings.Index(markup, "Plugins"), strings.Index(markup, ">Configs</span>"))
			topbar := navigationMarkup(t, string(content), `<nav class="desktop-top-navigation"`)
			assert.Contains(t, topbar, "Plugins")
			assert.Contains(t, topbar, "Configs")
			assert.NotContains(t, topbar, `href="/docs/plugins/overview/"`)
			if file == "configs/configuration/index.html" {
				assert.Contains(t, string(content), "<title>Configuration · Documentation</title>")
			}
		})
	}
}

// TestNavigationDefaultsToFilesystemTree confirms no navigation entries retain automatic discovery.
func TestNavigationDefaultsToFilesystemTree(t *testing.T) {
	t.Parallel()
	cfg := navigationTestConfig(t)
	plan, err := planBuild(cfg)
	require.NoError(t, err)
	assert.Len(t, plan.navigationTree, 3)
	assert.Equal(t, "configs", plan.navigationTree[0].Title)
}

// navigationTestConfig creates a source tree with files in unrelated directories.
func navigationTestConfig(t *testing.T) Config {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(root, "docs")
	for name, body := range map[string]string{
		"index.md":                            "# Home\n",
		"configs/configuration.md":            "# Configuration\n",
		"plugins/overview.md":                 "# Overview\n",
		"plugins/development/architecture.md": "# Architecture\n",
		"plugins-new/development/sdk.md":      "# SDK\n",
	} {
		filename := filepath.Join(source, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(filename), 0o755))
		require.NoError(t, os.WriteFile(filename, []byte(body), 0o644))
	}
	cfg := DefaultConfig()
	cfg.SourceDir = source
	cfg.OutputDir = filepath.Join(root, "output")
	return cfg
}

// navigationMarkup extracts the relevant menu without mixing sidebar and topbar assertions.
func navigationMarkup(t *testing.T, output, start string) string {
	t.Helper()
	_, markup, found := strings.Cut(output, start)
	require.True(t, found, "navigation menu %q not found", start)
	markup, _, found = strings.Cut(markup, "</nav>")
	require.True(t, found, "navigation menu %q is not closed", start)
	return markup
}
