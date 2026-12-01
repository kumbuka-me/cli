package site

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNavigationConfigReadsSiblingArrays checks the compact static-site TOML format.
func TestNavigationConfigReadsSiblingArrays(t *testing.T) {
	t.Parallel()
	filename := filepath.Join(t.TempDir(), "site.toml")
	require.NoError(t, os.WriteFile(filename, []byte(`[navigation]
"/" = ["intro", "guides"]
"guides" = ["basic", "advanced"]
`), 0o600))

	cfg, err := LoadConfig(filename, true)
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{
		"/":      {"intro", "guides"},
		"guides": {"basic", "advanced"},
	}, cfg.Navigation)
}

// TestNavigationRejectsMalformedSiblingLists checks canonical parents, children, and duplicates.
func TestNavigationRejectsMalformedSiblingLists(t *testing.T) {
	t.Parallel()
	for name, order := range map[string]map[string][]string{
		"blank parent":     {"": {"guides"}},
		"absolute parent":  {"/guides": {"basic"}},
		"trailing slash":   {"guides/": {"basic"}},
		"dot parent":       {"guides/../other": {"basic"}},
		"empty component":  {"guides//other": {"basic"}},
		"backslash parent": {`guides\other`: {"basic"}},
		"blank child":      {"/": {""}},
		"nested child":     {"/": {"guides/basic"}},
		"dot child":        {"/": {".."}},
		"backslash child":  {"/": {`guides\basic`}},
		"duplicate child":  {"/": {"guides", "guides"}},
		"whitespace child": {"/": {" guides"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg := DefaultConfig()
			cfg.Navigation = order
			assert.ErrorContains(t, validateConfigValues(cfg), "navigation[")
		})
	}
}

// TestNavigationRejectsMissingChildren checks stale parent and child references.
func TestNavigationRejectsMissingChildren(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	source := filepath.Join(root, "docs")
	require.NoError(t, os.MkdirAll(filepath.Join(source, "guides"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(source, "index.md"), []byte("# Home\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(source, "guides", "basic.md"), []byte("# Basic\n"), 0o644))

	t.Run("unknown parent", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.SourceDir = source
		cfg.OutputDir = filepath.Join(root, "unknown-parent")
		cfg.Navigation = map[string][]string{"missing": {"basic"}}
		_, err := planBuild(cfg)
		require.ErrorContains(t, err, `navigation["missing"] does not match a page or folder`)
	})
	t.Run("unknown child", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.SourceDir = source
		cfg.OutputDir = filepath.Join(root, "unknown-child")
		cfg.Navigation = map[string][]string{"guides": {"missing"}}
		_, err := planBuild(cfg)
		require.ErrorContains(t, err, `navigation["guides"] refers to missing child "missing"`)
	})
	t.Run("not direct child", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.SourceDir = source
		cfg.OutputDir = filepath.Join(root, "not-direct")
		cfg.Navigation = map[string][]string{"/": {"basic"}}
		_, err := planBuild(cfg)
		require.ErrorContains(t, err, `navigation["/"] refers to missing child "basic"`)
	})
}

// TestNavigationAppearsInEveryGeneratedNavigation checks pages and supporting routes.
func TestNavigationAppearsInEveryGeneratedNavigation(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	source := filepath.Join(root, "docs")
	require.NoError(t, os.MkdirAll(filepath.Join(source, "guides"), 0o755))
	for name, body := range map[string]string{
		"index.md":           "# Home\n",
		"alpha.md":           "# Alpha\n",
		"zulu.md":            "# Zulu\n",
		"guides/basic.md":    "# Basic\n",
		"guides/advanced.md": "# Advanced\n",
	} {
		filename := filepath.Join(source, name)
		require.NoError(t, os.WriteFile(filename, []byte(body), 0o644))
	}
	cfg := DefaultConfig()
	cfg.SourceDir = source
	cfg.OutputDir = filepath.Join(root, "output")
	cfg.SiteURL = "https://example.test/docs/"
	cfg.Navigation = map[string][]string{
		"/":      {"zulu", "guides"},
		"guides": {"basic"},
	}
	builder := newBuilder(staticAssets)
	builder.renderer = testMarkdownRenderer(t)
	_, err := builder.build(context.Background(), cfg)
	require.NoError(t, err)

	// Explicitly listed entries precede unlisted siblings, including folders.
	// Within the guides folder, Basic precedes the alphabetical Advanced default.
	// Check each navigation independently: the topbar is rendered before the sidebar.
	for _, file := range []string{"index.html", "alpha/index.html", "guides/basic/index.html", "search/index.html", "404.html"} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			html, err := os.ReadFile(filepath.Join(cfg.OutputDir, filepath.FromSlash(file)))
			require.NoError(t, err)
			output := string(html)

			t.Run("sidebar", func(t *testing.T) {
				markup := navigationMarkup(t, output, `<nav data-navigation data-navigation-remember="false">`)
				assertNavigationOrder(t, markup, `data-nav-path="guides"`)
			})
			t.Run("topbar", func(t *testing.T) {
				markup := navigationMarkup(t, output, `<nav class="desktop-top-navigation"`)
				assertNavigationOrder(t, markup, `<span>guides</span>`)
			})
		})
	}
}

// navigationMarkup extracts one navigation menu so assertions cannot span separate menus.
func navigationMarkup(t *testing.T, output, start string) string {
	t.Helper()
	_, markup, found := strings.Cut(output, start)
	require.True(t, found, "navigation menu %q not found", start)
	markup, _, found = strings.Cut(markup, "</nav>")
	require.True(t, found, "navigation menu %q is not closed", start)
	return markup
}

// assertNavigationOrder checks explicit root ordering and nested sibling ordering.
func assertNavigationOrder(t *testing.T, markup, guidesMarker string) {
	t.Helper()
	zulu := strings.Index(markup, `href="/docs/zulu/"`)
	guides := strings.Index(markup, guidesMarker)
	alpha := strings.Index(markup, `href="/docs/alpha/"`)
	basic := strings.Index(markup, `href="/docs/guides/basic/"`)
	advanced := strings.Index(markup, `href="/docs/guides/advanced/"`)
	require.NotEqual(t, -1, zulu)
	require.NotEqual(t, -1, guides)
	require.NotEqual(t, -1, alpha)
	require.NotEqual(t, -1, basic)
	require.NotEqual(t, -1, advanced)
	assert.Less(t, zulu, guides)
	assert.Less(t, guides, alpha)
	assert.Less(t, basic, advanced)
}

// TestNavigationAppliesToPluginSubpages checks the shared static capability tree.
func TestNavigationAppliesToPluginSubpages(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	source := filepath.Join(root, "docs")
	require.NoError(t, os.MkdirAll(filepath.Join(source, "guides"), 0o755))
	for _, name := range []string{"index.md", "guides/advanced.md", "guides/basic.md"} {
		require.NoError(t, os.WriteFile(filepath.Join(source, name), []byte("# Page\n"), 0o644))
	}
	cfg := DefaultConfig()
	cfg.SourceDir = source
	cfg.OutputDir = filepath.Join(root, "output")
	cfg.Navigation = map[string][]string{"guides": {"basic"}}
	plan, err := planBuild(cfg)
	require.NoError(t, err)
	children := plan.navigationTree[0].Children
	require.Len(t, children, 2)
	assert.Equal(t, "guides/basic", children[0].Slug)
	assert.Equal(t, "guides/advanced", children[1].Slug)
}
