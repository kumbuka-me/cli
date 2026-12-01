// Package build configures and runs the static-site build command.
package build

import (
	appkitconfig "github.com/containeroo/appkit/config"
	appkitlogging "github.com/containeroo/appkit/logging"
	"github.com/containeroo/tinyflags"
	"github.com/kumbuka-me/cli/internal/site"
	"github.com/kumbuka-me/kumbuka/pkg/domain"
)

// Config contains the resolved build command configuration.
type Config struct {
	// ConfigPath is the site configuration file used for rebuild watching.
	ConfigPath string
	// Site contains the effective static-site configuration.
	Site site.Config
	// LogFormat selects text or JSON command logging.
	LogFormat appkitlogging.LogFormat
}

// BindFlags registers build flags and returns a resolver for the effective configuration.
func BindFlags(flags *tinyflags.FlagSet) func() (Config, error) {
	defaults := site.DefaultConfig()

	configPath := flags.String("config", site.DefaultConfigPath, "YAML site configuration file (legacy TOML supported)").
		Placeholder("FILE")
	siteName := flags.String("site-name", defaults.SiteName, "Site title").
		NotEmpty().
		Placeholder("NAME")
	siteURL := flags.String("site-url", defaults.SiteURL, "Published site URL").Placeholder("URL")
	source := flags.String("source", defaults.SourceDir, "Markdown source directory").
		NotEmpty().
		Placeholder("DIR")
	output := flags.String("output", defaults.OutputDir, "Generated site directory").
		NotEmpty().
		Placeholder("DIR")
	theme := flags.String("theme", defaults.Theme, "Theme").
		NotEmpty().
		Placeholder("THEME")
	language := flags.String("language", defaults.Language, "HTML content language").
		NotEmpty().
		Placeholder("LANG")
	navigationStyle := flags.String("navigation-style", string(defaults.NavigationStyle), "Desktop navigation style").
		Choices(string(domain.NavigationStyleSidebar), string(domain.NavigationStyleTopbar), string(domain.NavigationStyleTree)).
		Placeholder("STYLE")
	navigationDensity := flags.String("navigation-density", string(defaults.NavigationDensity), "Navigation density").
		Choices(string(domain.NavigationDensityComfortable), string(domain.NavigationDensityCompact)).
		Placeholder("DENSITY")
	sidebarWidth := flags.Int("sidebar-width", defaults.SidebarWidth, "Desktop sidebar width in pixels").
		Validate(site.ValidateSidebarWidth).
		Placeholder("PIXELS")
	pluginsFile := flags.String("plugins", defaults.PluginsFile, "Static plugin dependency file").
		NotEmpty().
		Placeholder("FILE")
	robots := flags.String("robots", string(defaults.RobotsPolicy), "robots.txt policy").
		Choices(string(domain.RobotsPolicyAllow), string(domain.RobotsPolicyDisallow), string(domain.RobotsPolicyNone)).
		Placeholder("POLICY")
	var logFormat appkitlogging.LogFormat
	finishLogFormat := appkitconfig.RegisterLogFormat(flags, &logFormat)

	return func() (Config, error) {
		finishLogFormat()
		cfg, err := site.LoadConfig(*configPath.Value(), configPath.Changed())
		if err != nil {
			return Config{}, err
		}

		if siteName.Changed() {
			cfg.SiteName = *siteName.Value()
		}
		if siteURL.Changed() {
			cfg.SiteURL = *siteURL.Value()
		}
		if source.Changed() {
			cfg.SourceDir = *source.Value()
		}
		if output.Changed() {
			cfg.OutputDir = *output.Value()
		}
		if theme.Changed() {
			cfg.Theme = *theme.Value()
		}
		if language.Changed() {
			cfg.Language = *language.Value()
		}
		if navigationStyle.Changed() {
			cfg.NavigationStyle = domain.NavigationStyle(*navigationStyle.Value())
		}
		if navigationDensity.Changed() {
			cfg.NavigationDensity = domain.NavigationDensity(*navigationDensity.Value())
		}
		if sidebarWidth.Changed() {
			cfg.SidebarWidth = *sidebarWidth.Value()
		}
		if pluginsFile.Changed() {
			cfg.PluginsFile = *pluginsFile.Value()
		}
		if robots.Changed() {
			cfg.RobotsPolicy = domain.RobotsPolicy(*robots.Value())
		}
		if err := site.ValidateConfig(cfg); err != nil {
			return Config{}, err
		}

		return Config{
			ConfigPath: *configPath.Value(),
			Site:       cfg,
			LogFormat:  logFormat,
		}, nil
	}
}
