package site

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kumbuka-me/cli/internal/pluginproject"
	"github.com/kumbuka-me/cli/internal/tomlerror"
	"github.com/kumbuka-me/kumbuka/pkg/domain"
	"github.com/kumbuka-me/kumbuka/pkg/themes"
	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v4"
)

const DefaultConfigPath = "kumbuka-site.yaml"

// Config contains filesystem-backed static site build settings.
type Config struct {
	// ProjectRoot is the directory containing the site configuration, not a YAML option.
	ProjectRoot string `toml:"-" yaml:"-"`
	// publishedOutputDir retains the real output directory during staged builds.
	publishedOutputDir string
	// Logo is the optional site logo file.
	Logo string `toml:"logo" yaml:"logo"`
	// Favicon is the optional modern favicon file.
	Favicon string `toml:"favicon" yaml:"favicon"`
	// FaviconICO is the optional legacy ICO favicon file.
	FaviconICO string `toml:"favicon_ico" yaml:"favicon_ico"`
	// AssetsDir is an optional directory copied below the generated assets path.
	AssetsDir string `toml:"assets_dir" yaml:"assets_dir"`
	// CustomCSS is an optional stylesheet loaded after built-in and plugin styles.
	CustomCSS string `toml:"custom_css" yaml:"custom_css"`
	// SiteName is the title displayed by generated pages.
	SiteName string `toml:"site_name" yaml:"site_name"`
	// Footer is optional plain text displayed below generated pages.
	Footer string `toml:"footer" yaml:"footer"`
	// SiteURL is the published base URL used to derive generated paths and sitemap URLs.
	SiteURL string `toml:"site_url" yaml:"site_url"`
	// SourceDir contains Markdown pages and source assets.
	SourceDir string `toml:"source_dir" yaml:"source_dir"`
	// OutputDir receives the generated static site.
	OutputDir string `toml:"output_dir" yaml:"output_dir"`
	// Theme selects the initial Kumbuka theme.
	Theme string `toml:"theme" yaml:"theme"`
	// Language becomes the generated HTML content language.
	Language string `toml:"language" yaml:"language"`
	// NavigationStyle selects the desktop navigation layout.
	NavigationStyle domain.NavigationStyle `toml:"navigation_style" yaml:"navigation_style"`
	// CodeCopyButtons enables clipboard buttons on rendered code blocks.
	CodeCopyButtons bool `toml:"code_copy_buttons" yaml:"code_copy_buttons"`
	// NavigationDensity selects the navigation spacing preset.
	NavigationDensity domain.NavigationDensity `toml:"navigation_density" yaml:"navigation_density"`
	// Navigation defines an optional ordered tree of explicit pages and sections.
	Navigation []NavigationEntry `toml:"navigation" yaml:"nav"`
	// SidebarWidth is the desktop sidebar width in pixels.
	SidebarWidth int `toml:"sidebar_width" yaml:"sidebar_width"`
	// ExpandContentWhenHidden lets static pages reclaim hidden navigation and page-contents space.
	ExpandContentWhenHidden bool `toml:"expand_content_when_hidden" yaml:"expand_content_when_hidden"`
	// RobotsPolicy controls generated robots.txt content.
	RobotsPolicy domain.RobotsPolicy `toml:"robots" yaml:"robots"`
	// ExternalLinks contains configured top-bar links.
	ExternalLinks []domain.ExternalLink `toml:"external_links" yaml:"-"`
	// PluginsFile is the project dependency file selected outside site configuration.
	PluginsFile string `toml:"-" yaml:"-"`
}

// yamlSiteConfig decodes YAML settings independently of the shared domain package.
type yamlSiteConfig struct {
	// Config contains the common YAML and TOML site settings.
	Config `yaml:",inline"`
	// ExternalLinks uses a local YAML representation of shared links.
	ExternalLinks []yamlExternalLink `yaml:"external_links"`
}

// yamlExternalLink mirrors external link settings for strict YAML decoding.
type yamlExternalLink struct {
	// Label is the rendered text of the external link.
	Label string `yaml:"label"`
	// URL is the destination of the external link.
	URL string `yaml:"url"`
	// Icon names its optional icon.
	Icon string `yaml:"icon"`
	// Description provides supporting link text.
	Description string `yaml:"description"`
	// HoverEffect configures interaction feedback.
	HoverEffect domain.ExternalLinkHoverEffect `yaml:"hover_effect"`
	// HoverText is the optional tooltip template.
	HoverText string `yaml:"hover_text"`
}

// domainLink converts the YAML representation into the shared navigation settings.
func (link yamlExternalLink) domainLink() domain.ExternalLink {
	return domain.ExternalLink{
		Label:       link.Label,
		URL:         link.URL,
		Icon:        link.Icon,
		Description: link.Description,
		HoverEffect: link.HoverEffect,
		HoverText:   link.HoverText,
	}
}

// DefaultConfig returns generic zero-infrastructure static site defaults.
func DefaultConfig() Config {
	return defaultConfig()
}

// defaultConfig returns generic zero-infrastructure static site defaults.
func defaultConfig() Config {
	preferences := domain.DefaultUserPreferences()

	return Config{
		ProjectRoot:             ".",
		SiteName:                "Documentation",
		SourceDir:               "docs",
		OutputDir:               "site",
		Theme:                   themes.DefaultTheme,
		Language:                "en",
		NavigationStyle:         preferences.NavigationStyle,
		CodeCopyButtons:         true,
		NavigationDensity:       preferences.NavigationDensity,
		SidebarWidth:            preferences.SidebarWidth,
		ExpandContentWhenHidden: true,
		RobotsPolicy:            domain.RobotsPolicyAllow,
		PluginsFile:             pluginproject.DefaultFile,
	}
}

// LoadConfig reads an optional YAML or legacy TOML site configuration and resolves asset paths.
func LoadConfig(filename string, required bool) (Config, error) {
	return loadConfig(filename, required)
}

// loadConfig reads an optional YAML or legacy TOML site configuration and resolves asset paths.
func loadConfig(filename string, required bool) (Config, error) {
	config := defaultConfig()
	file, err := os.Open(filename)
	if errors.Is(err, os.ErrNotExist) && !required {
		config.resolvePaths(filepath.Dir(filename))
		return config, nil
	}
	if err != nil {
		return Config{}, err
	}
	defer file.Close() // nolint:errcheck

	if err := decodeSiteConfig(file, filename, &config); err != nil {
		return Config{}, err
	}

	config.resolvePaths(filepath.Dir(filename))
	config = normalizeConfig(config)
	if err := validateConfig(config); err != nil {
		return Config{}, err
	}

	return config, nil
}

// decodeSiteConfig decodes YAML by default and accepts explicit legacy TOML files.
func decodeSiteConfig(file io.Reader, filename string, config *Config) error {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".toml":
		if err := toml.NewDecoder(file).DisallowUnknownFields().Decode(config); err != nil {
			return fmt.Errorf("parse %s: %w", filename, tomlerror.Explain(err))
		}
	case ".yaml", ".yml":
		parsed := yamlSiteConfig{Config: *config}
		decoder := yaml.NewDecoder(file)
		decoder.KnownFields(true)
		if err := decoder.Decode(&parsed); err != nil && err != io.EOF {
			return fmt.Errorf("parse %s: %w", filename, err)
		}
		*config = parsed.Config
		for _, link := range parsed.ExternalLinks {
			config.ExternalLinks = append(config.ExternalLinks, link.domainLink())
		}
		var extra any
		if err := decoder.Decode(&extra); err != io.EOF {
			if err == nil {
				return fmt.Errorf("parse %s: multiple YAML documents are not supported", filename)
			}
			return fmt.Errorf("parse %s: %w", filename, err)
		}
	default:
		return fmt.Errorf("site configuration %s must have a .yaml, .yml, or .toml extension", filename)
	}
	return nil
}

// ValidateConfig validates the complete effective static-site configuration without mutating it.
func ValidateConfig(config Config) error {
	return validateConfig(normalizeConfig(config))
}

// ValidateSidebarWidth checks the supported static navigation width range.
func ValidateSidebarWidth(width int) error {
	return validateSidebarWidth(width)
}

// resolvePaths resolves config-owned filesystem paths relative to the config file.
func (c *Config) resolvePaths(configDir string) {
	c.ProjectRoot = configDir
	resolveRelativePath(configDir, &c.Logo)
	resolveRelativePath(configDir, &c.Favicon)
	resolveRelativePath(configDir, &c.FaviconICO)
	resolveRelativePath(configDir, &c.AssetsDir)
	resolveRelativePath(configDir, &c.CustomCSS)
	resolveRelativePath(configDir, &c.PluginsFile)
}

// resolveRelativePath resolves one non-empty relative path against the supplied directory.
func resolveRelativePath(baseDir string, filename *string) {
	if *filename == "" || filepath.IsAbs(*filename) {
		return
	}
	*filename = filepath.Clean(filepath.Join(baseDir, *filename))
}
