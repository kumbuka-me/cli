package site

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kumbuka-me/kumbuka/pkg/domain"
	"github.com/kumbuka-me/kumbuka/pkg/icons"
	"github.com/pelletier/go-toml/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigRejectsOverlappingSourceAndOutput(t *testing.T) {
	t.Parallel()

	t.Run("output inside source", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		config := defaultConfig()
		config.SourceDir = filepath.Join(root, "docs")
		config.OutputDir = filepath.Join(root, "docs", "site")

		assert.Error(t, validateBuildDirectories(config.SourceDir, config.OutputDir))
	})

	t.Run("source inside output", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		config := defaultConfig()
		config.SourceDir = filepath.Join(root, "site", "docs")
		config.OutputDir = filepath.Join(root, "site")

		assert.Error(t, validateBuildDirectories(config.SourceDir, config.OutputDir))
	})
}

func TestBrandingPathsRelativeToConfig(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	assetsDir := filepath.Join(root, "assets")
	contentDir := filepath.Join(root, "content")
	require.NoError(t, os.MkdirAll(assetsDir, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(contentDir, "assets"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(assetsDir, "never.svg"), []byte("logo"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(contentDir, "assets", "favicon.svg"), []byte("favicon"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(contentDir, "favicon.ico"), []byte("favicon ico"), 0o644))

	filename := filepath.Join(root, "kumbuka-site.toml")
	require.NoError(t, os.WriteFile(filename, []byte(`logo = "assets/never.svg"
favicon = "content/assets/favicon.svg"
favicon_ico = "content/favicon.ico"
assets_dir = "assets"
`), 0o644))

	config, err := loadConfig(filename, true)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(root, "assets", "never.svg"), config.Logo)
	assert.Equal(t, filepath.Join(root, "content", "assets", "favicon.svg"), config.Favicon)
	assert.Equal(t, filepath.Join(root, "content", "favicon.ico"), config.FaviconICO)
	assert.Equal(t, filepath.Join(root, "assets"), config.AssetsDir)
}

func TestPluginsFileDefaultsBesideConfig(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	configPath := filepath.Join(root, "kumbuka-site.toml")
	require.NoError(t, os.WriteFile(configPath, nil, 0o600))

	config, err := loadConfig(configPath, true)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(root, ".kumbukaplugins"), config.PluginsFile)
}

func TestPluginsFileDefaultsBesideMissingOptionalConfig(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	configPath := filepath.Join(root, "kumbuka-site.toml")

	config, err := loadConfig(configPath, false)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(root, ".kumbukaplugins"), config.PluginsFile)
}

func TestBrandingValidation(t *testing.T) {
	t.Parallel()

	t.Run("logo missing", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		config := defaultConfig()
		config.OutputDir = filepath.Join(root, "output")
		config.Logo = filepath.Join(root, "missing.svg")

		assert.ErrorContains(t, validateAssetPaths(config), "logo")
	})

	t.Run("logo inside output", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		config := defaultConfig()
		config.OutputDir = filepath.Join(root, "output")
		config.Logo = filepath.Join(config.OutputDir, "image.svg")

		assert.ErrorContains(t, validateAssetPaths(config), "separate from output_dir")
	})

	t.Run("favicon missing", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		config := defaultConfig()
		config.OutputDir = filepath.Join(root, "output")
		config.Favicon = filepath.Join(root, "missing.svg")

		assert.ErrorContains(t, validateAssetPaths(config), "favicon")
	})

	t.Run("favicon inside output", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		config := defaultConfig()
		config.OutputDir = filepath.Join(root, "output")
		config.Favicon = filepath.Join(config.OutputDir, "image.svg")

		assert.ErrorContains(t, validateAssetPaths(config), "separate from output_dir")
	})

	t.Run("favicon ico missing", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		config := defaultConfig()
		config.OutputDir = filepath.Join(root, "output")
		config.FaviconICO = filepath.Join(root, "missing.ico")

		assert.ErrorContains(t, validateAssetPaths(config), "favicon_ico")
	})

	t.Run("favicon ico inside output", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		config := defaultConfig()
		config.OutputDir = filepath.Join(root, "output")
		config.FaviconICO = filepath.Join(config.OutputDir, "favicon.ico")

		assert.ErrorContains(t, validateAssetPaths(config), "separate from output_dir")
	})

	t.Run("assets directory missing", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		config := defaultConfig()
		config.OutputDir = filepath.Join(root, "output")
		config.AssetsDir = filepath.Join(root, "missing")

		assert.ErrorContains(t, validateAssetPaths(config), "assets_dir")
	})

	t.Run("assets directory contains output", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		config := defaultConfig()
		config.AssetsDir = filepath.Join(root, "assets")
		config.OutputDir = filepath.Join(config.AssetsDir, "site")
		require.NoError(t, os.MkdirAll(config.AssetsDir, 0o755))

		assert.ErrorContains(t, validateAssetPaths(config), "separate from output_dir")
	})
}

func TestDefaultConfigUsesGenericBranding(t *testing.T) {
	t.Parallel()

	config := defaultConfig()

	assert.Equal(t, "Documentation", config.SiteName)
	assert.Empty(t, config.Footer)
	assert.Empty(t, config.Logo)
	assert.Empty(t, config.Favicon)
	assert.Empty(t, config.FaviconICO)
	assert.Equal(t, domain.NavigationStyleSidebar, config.NavigationStyle)
	assert.True(t, config.CodeCopyButtons)
	assert.Equal(t, domain.NavigationDensityComfortable, config.NavigationDensity)
	assert.Equal(t, domain.DefaultSidebarWidth, config.SidebarWidth)
	assert.Equal(t, domain.RobotsPolicyAllow, config.RobotsPolicy)
}

func TestFooterConfiguration(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	filename := filepath.Join(root, "site.toml")
	require.NoError(t, os.WriteFile(filename, []byte(`footer = "  Built with Kumbuka  "`), 0o600))

	config, err := loadConfig(filename, true)

	require.NoError(t, err)
	assert.Equal(t, "Built with Kumbuka", config.Footer)
}

func TestNavigationPresentationConfiguration(t *testing.T) {
	t.Parallel()

	t.Run("loads presentation settings", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		filename := filepath.Join(root, "site.toml")
		require.NoError(t, os.WriteFile(filename, []byte(`
navigation_style = "tree"
navigation_density = "compact"
sidebar_width = 360
`), 0o600))

		config, err := loadConfig(filename, true)

		require.NoError(t, err)
		assert.Equal(t, domain.NavigationStyleTree, config.NavigationStyle)
		assert.Equal(t, domain.NavigationDensityCompact, config.NavigationDensity)
		assert.Equal(t, 360, config.SidebarWidth)
	})

	t.Run("rejects unknown navigation style", func(t *testing.T) {
		t.Parallel()

		config := defaultConfig()
		config.NavigationStyle = "columns"

		assert.ErrorContains(t, validateConfigValues(config), "navigation_style must be sidebar, topbar, or tree")
	})

	t.Run("rejects unknown navigation density", func(t *testing.T) {
		t.Parallel()

		config := defaultConfig()
		config.NavigationDensity = "dense"

		assert.ErrorContains(t, validateConfigValues(config), "navigation_density must be comfortable or compact")
	})

	t.Run("rejects sidebar width below range", func(t *testing.T) {
		t.Parallel()

		config := defaultConfig()
		config.SidebarWidth = domain.MinSidebarWidth - 1

		assert.ErrorContains(t, validateConfigValues(config), "sidebar_width must be between 220 and 420 pixels")
	})

	t.Run("rejects sidebar width above range", func(t *testing.T) {
		t.Parallel()

		config := defaultConfig()
		config.SidebarWidth = domain.MaxSidebarWidth + 1

		assert.ErrorContains(t, validateConfigValues(config), "sidebar_width must be between 220 and 420 pixels")
	})
}

func TestRobotsConfiguration(t *testing.T) {
	t.Parallel()

	t.Run("loads policy", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		filename := filepath.Join(root, "site.toml")
		require.NoError(t, os.WriteFile(filename, []byte(`robots = "none"`), 0o600))

		config, err := loadConfig(filename, true)

		require.NoError(t, err)
		assert.Equal(t, domain.RobotsPolicyNone, config.RobotsPolicy)
	})

	t.Run("rejects unknown policy", func(t *testing.T) {
		t.Parallel()

		config := defaultConfig()
		config.RobotsPolicy = "sometimes"

		assert.ErrorContains(t, validateConfigValues(config), "robots must be allow, disallow, or none")
	})
}

func TestExternalLinkConfiguration(t *testing.T) {
	t.Parallel()

	t.Run("loads and normalizes links", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		filename := filepath.Join(root, "site.toml")
		require.NoError(t, os.WriteFile(filename, []byte(`
[[external_links]]
label = " Repository "
url = " https://github.com/kumbuka-me/kumbuka "
icon = " github-simple "
description = " v2.4.1 "
hover_effect = " lift "
hover_text = " {{label }} | {{description}} "
`), 0o600))

		config, err := loadConfig(filename, true)

		require.NoError(t, err)
		require.Len(t, config.ExternalLinks, 1)
		assert.Equal(t, "Repository", config.ExternalLinks[0].Label)
		assert.Equal(t, "https://github.com/kumbuka-me/kumbuka", config.ExternalLinks[0].URL)
		assert.Equal(t, "github-simple", config.ExternalLinks[0].Icon)
		assert.Equal(t, "v2.4.1", config.ExternalLinks[0].Description)
		assert.Equal(t, domain.ExternalLinkHoverLift, config.ExternalLinks[0].HoverEffect)
		assert.Equal(t, "{{label }} | {{description}}", config.ExternalLinks[0].HoverText)
	})

	t.Run("rejects unsafe URL", func(t *testing.T) {
		t.Parallel()

		config := defaultConfig()
		config.ExternalLinks = []domain.ExternalLink{{Label: "Repository", URL: "javascript:alert(1)"}}

		assert.ErrorContains(t, validateExternalLinks(config.ExternalLinks), "HTTP or HTTPS")
	})

	t.Run("rejects malformed icon name", func(t *testing.T) {
		t.Parallel()

		config := defaultConfig()
		config.ExternalLinks = []domain.ExternalLink{{Label: "Repository", URL: "https://example.test", Icon: "Not An Icon!"}}

		assert.ErrorContains(t, validateExternalLinks(config.ExternalLinks), "valid icon name")
	})

	t.Run("rejects unavailable icon after plugins are loaded", func(t *testing.T) {
		t.Parallel()

		links := []domain.ExternalLink{{Label: "Repository", URL: "https://example.test", Icon: "not-an-icon"}}

		assert.ErrorContains(t, validateExternalLinkIcons(links, icons.Builtin()), "available icon")
	})

	t.Run("rejects unknown hover effect", func(t *testing.T) {
		t.Parallel()

		config := defaultConfig()
		config.ExternalLinks = []domain.ExternalLink{{Label: "Repository", URL: "https://example.test", HoverEffect: "bounce"}}

		assert.ErrorContains(t, validateExternalLinks(config.ExternalLinks), "hover_effect")
	})
}

func TestConfigReportsUnknownTOMLFields(t *testing.T) {
	t.Parallel()

	filename := filepath.Join(t.TempDir(), "site.toml")
	require.NoError(t, os.WriteFile(filename, []byte(`site_name = "Example"
mermaid = true
unused_option = "value"
`), 0o600))

	_, err := loadConfig(filename, true)

	require.Error(t, err)
	assert.ErrorContains(t, err, "parse "+filename+": unknown TOML fields:")
	assert.ErrorContains(t, err, "line 2, column 1: \"mermaid\"")
	assert.ErrorContains(t, err, "line 3, column 1: \"unused_option\"")

	var original *toml.StrictMissingError
	assert.True(t, errors.As(err, &original))
}

// TestYAMLSiteConfig reads the primary YAML format with all configurable external link options.
func TestYAMLSiteConfig(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	file := filepath.Join(root, "kumbuka-site.yaml")
	require.NoError(t, os.WriteFile(file, []byte(`site_name: Kumbuka
site_url: https://example.test/docs/
source_dir: content
output_dir: site
navigation_style: tree
code_copy_buttons: false
navigation_density: compact
expand_content_when_hidden: false
sidebar_width: 300
robots: disallow
external_links:
  - label: Repository
    url: https://github.com/kumbuka-me/kumbuka
    icon: github-simple
    description: GitHub
    hover_effect: lift
    hover_text: "{{label}} | {{description}}"
nav:
  - Getting Started: getting-started.md
  - Installation:
      - Docker: installation/docker.md
      - Kubernetes: installation/kubernetes.md
  - Configuration: configuration.md
`), 0o600))

	config, err := LoadConfig(file, true)
	require.NoError(t, err)
	assert.Equal(t, "Kumbuka", config.SiteName)
	assert.Equal(t, "https://example.test/docs/", config.SiteURL)
	assert.Equal(t, "content", config.SourceDir)
	assert.False(t, config.CodeCopyButtons)
	assert.Equal(t, domain.NavigationStyleTree, config.NavigationStyle)
	assert.Equal(t, domain.NavigationDensityCompact, config.NavigationDensity)
	assert.False(t, config.ExpandContentWhenHidden)
	assert.Equal(t, 300, config.SidebarWidth)
	assert.Equal(t, domain.RobotsPolicyDisallow, config.RobotsPolicy)
	require.Len(t, config.ExternalLinks, 1)
	assert.Equal(t, "lift", string(config.ExternalLinks[0].HoverEffect))
	assert.Equal(t, "{{label}} | {{description}}", config.ExternalLinks[0].HoverText)
	assert.Equal(t, []NavigationEntry{
		{Title: "Getting Started", Page: "getting-started.md"},
		{Title: "Installation", Children: []NavigationEntry{
			{Title: "Docker", Page: "installation/docker.md"},
			{Title: "Kubernetes", Page: "installation/kubernetes.md"},
		}},
		{Title: "Configuration", Page: "configuration.md"},
	}, config.Navigation)
}

// TestYAMLSiteRejectsUnknownFields rejects typos instead of silently using defaults.
func TestYAMLSiteRejectsUnknownFields(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "site.yaml")
	require.NoError(t, os.WriteFile(file, []byte("site_name: Kumbuka\nnot_a_setting: yes\n"), 0o600))
	_, err := LoadConfig(file, true)
	require.ErrorContains(t, err, "not_a_setting")
}

// TestYAMLSiteRejectsMultipleDocuments rejects configuration streams.
func TestYAMLSiteRejectsMultipleDocuments(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "site.yaml")
	require.NoError(t, os.WriteFile(file, []byte("site_name: One\n---\nsite_name: Two\n"), 0o600))
	_, err := LoadConfig(file, true)
	require.ErrorContains(t, err, "multiple YAML documents")
}

// TestYAMLSiteRetainsDefaults ensures empty YAML is equivalent to an omitted configuration.
func TestYAMLSiteRetainsDefaults(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "site.yaml")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	config, err := LoadConfig(file, true)
	require.NoError(t, err)
	assert.Equal(t, "Documentation", config.SiteName)
	assert.True(t, config.ExpandContentWhenHidden)
}
