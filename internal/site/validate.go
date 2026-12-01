package site

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kumbuka-me/cli/internal/pathutil"
	"github.com/kumbuka-me/kumbuka/pkg/domain"
	"github.com/kumbuka-me/kumbuka/pkg/icons"
)

// normalizeConfig returns a build configuration with canonical plugin-independent presentation values.
func normalizeConfig(config Config) Config {
	config.Footer = strings.TrimSpace(config.Footer)
	config.SiteURL = strings.TrimSpace(config.SiteURL)
	config.ExternalLinks = normalizeExternalLinks(config.ExternalLinks)
	return config
}

// normalizeExternalLinks clones and canonicalizes configurable top-bar links.
func normalizeExternalLinks(links []domain.ExternalLink) []domain.ExternalLink {
	normalized := slices.Clone(links)
	for index := range normalized {
		link := &normalized[index]
		link.Label = strings.TrimSpace(link.Label)
		link.URL = strings.TrimSpace(link.URL)
		link.Icon = strings.TrimSpace(link.Icon)
		link.Description = strings.TrimSpace(link.Description)
		link.HoverEffect = domain.ExternalLinkHoverEffect(strings.TrimSpace(string(link.HoverEffect)))
		link.HoverText = strings.TrimSpace(link.HoverText)
		if link.HoverEffect == "" {
			link.HoverEffect = domain.EffectiveExternalLinkHoverEffect("")
		}
	}
	return normalized
}

// validateConfig validates every static-site invariant independent of how the configuration was constructed.
func validateConfig(config Config) error {
	if err := validateConfigValues(config); err != nil {
		return err
	}
	if err := validateBuildDirectories(config.SourceDir, config.OutputDir); err != nil {
		return err
	}
	if err := validateAssetPaths(config); err != nil {
		return err
	}
	if err := validateBrandingFormats(config); err != nil {
		return err
	}
	return validateExternalLinks(config.ExternalLinks)
}

// validateConfigValues validates scalar values shared by file, CLI, and programmatic configuration.
func validateConfigValues(config Config) error {
	if config.SiteName == "" {
		return errors.New("site_name must not be empty")
	}
	if config.SourceDir == "" {
		return errors.New("source_dir must not be empty")
	}
	if config.OutputDir == "" {
		return errors.New("output_dir must not be empty")
	}
	if config.Theme == "" {
		return errors.New("theme must not be empty")
	}
	if config.Language == "" {
		return errors.New("language must not be empty")
	}
	if err := validateSiteURL(config.SiteURL); err != nil {
		return err
	}
	if !domain.ValidNavigationStyle(config.NavigationStyle) {
		return errors.New("navigation_style must be sidebar, topbar, or tree")
	}
	if !domain.ValidNavigationDensity(config.NavigationDensity) {
		return errors.New("navigation_density must be comfortable or compact")
	}
	if err := validateSidebarWidth(config.SidebarWidth); err != nil {
		return err
	}
	if err := validateNavigation(config.Navigation); err != nil {
		return err
	}
	if !domain.ValidRobotsPolicy(config.RobotsPolicy) {
		return errors.New("robots must be allow, disallow, or none")
	}

	return nil
}

// validateSiteURL checks the optional published base URL used by static-site output.
func validateSiteURL(value string) error {
	if value == "" {
		return nil
	}

	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || !isHTTPURL(parsed) {
		return errors.New("site_url must be an absolute HTTP or HTTPS URL")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("site_url must not contain credentials, a query, or a fragment")
	}
	return nil
}

// isHTTPURL reports whether parsed uses the HTTP or HTTPS scheme.
func isHTTPURL(parsed *url.URL) bool {
	return strings.EqualFold(parsed.Scheme, "http") || strings.EqualFold(parsed.Scheme, "https")
}

// validateSidebarWidth checks the supported static navigation width range.
func validateSidebarWidth(width int) error {
	if !domain.ValidSidebarWidth(width) {
		return fmt.Errorf("sidebar_width must be between %d and %d pixels", domain.MinSidebarWidth, domain.MaxSidebarWidth)
	}

	return nil
}

// validateExternalLinks validates canonical configurable top-bar links without mutating the caller.
func validateExternalLinks(links []domain.ExternalLink) error {
	for index, link := range links {
		if link.Label == "" {
			return fmt.Errorf("external_links[%d].label is required", index)
		}
		if !validExternalLinkURL(link.URL) {
			return fmt.Errorf("external_links[%d].url must be an absolute HTTP or HTTPS URL", index)
		}
		if link.Icon != "" && !icons.ValidName(link.Icon) {
			return fmt.Errorf("external_links[%d].icon must be a valid icon name", index)
		}
		if !domain.ValidExternalLinkHoverEffect(link.HoverEffect) {
			return fmt.Errorf("external_links[%d].hover_effect must be highlight, lift, or none", index)
		}
	}

	return nil
}

// validateExternalLinkIcons verifies icon availability after project plugins are loaded.
func validateExternalLinkIcons(links []domain.ExternalLink, catalog *icons.Catalog) error {
	for index, link := range links {
		if icon := strings.TrimSpace(link.Icon); icon != "" && !catalog.IsIcon(icon) {
			return fmt.Errorf("external_links[%d].icon must be an available icon", index)
		}
	}
	return nil
}

// validExternalLinkURL reports whether value is an absolute HTTP or HTTPS URL.
func validExternalLinkURL(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Host == "" {
		return false
	}

	return isHTTPURL(parsed)
}

// validateBuildDirectories rejects source and output directory overlap.
func validateBuildDirectories(sourceDir, outputDir string) error {
	source, err := pathutil.ResolveExisting(sourceDir)
	if err != nil {
		return err
	}
	output, err := pathutil.ResolveExisting(outputDir)
	if err != nil {
		return err
	}
	if directoriesOverlap(source, output) {
		return errors.New("source_dir and output_dir must be separate directories")
	}
	return nil
}

// validateAssetPaths checks configured branding files and the optional asset directory.
func validateAssetPaths(config Config) error {
	if err := validateConfiguredPath("logo", config.Logo, config.OutputDir, false); err != nil {
		return err
	}
	if err := validateConfiguredPath("favicon", config.Favicon, config.OutputDir, false); err != nil {
		return err
	}
	if err := validateConfiguredPath("favicon_ico", config.FaviconICO, config.OutputDir, false); err != nil {
		return err
	}
	if err := validateConfiguredPath("custom_css", config.CustomCSS, config.OutputDir, false); err != nil {
		return err
	}
	if config.CustomCSS != "" && !strings.EqualFold(filepath.Ext(config.CustomCSS), ".css") {
		return errors.New("custom_css must be a CSS file")
	}
	return validateConfiguredPath("assets_dir", config.AssetsDir, config.OutputDir, true)
}

// validateConfiguredPath checks one configured file or directory and prevents output overlap.
func validateConfiguredPath(name, filename, outputDir string, directory bool) error {
	if filename == "" {
		return nil
	}

	absolute, err := pathutil.ResolveExisting(filename)
	if err != nil {
		return err
	}
	output, err := pathutil.ResolveExisting(outputDir)
	if err != nil {
		return err
	}
	if pathOverlapsOutput(absolute, output, directory) {
		return fmt.Errorf("%s must be separate from output_dir", name)
	}

	info, err := os.Stat(filename)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if directory && !info.IsDir() {
		return fmt.Errorf("%s must be a directory", name)
	}
	if !directory && !info.Mode().IsRegular() {
		return fmt.Errorf("%s must be a regular file", name)
	}
	return nil
}

// pathOverlapsOutput reports whether a configured path would read from generated output.
func pathOverlapsOutput(pathname, output string, directory bool) bool {
	if pathutil.Contains(output, pathname) {
		return true
	}
	return directory && pathutil.Contains(pathname, output)
}

// validateBrandingFormats checks configured branding file extensions.
func validateBrandingFormats(config Config) error {
	if err := validateImageFormat("logo", config.Logo); err != nil {
		return err
	}
	if err := validateImageFormat("favicon", config.Favicon); err != nil {
		return err
	}
	if config.FaviconICO != "" && !strings.EqualFold(filepath.Ext(config.FaviconICO), ".ico") {
		return errors.New("favicon_ico must be an ICO file")
	}
	return nil
}

// validateImageFormat accepts browser-compatible image extensions for configurable branding.
func validateImageFormat(name, filename string) error {
	if filename == "" {
		return nil
	}

	switch strings.ToLower(filepath.Ext(filename)) {
	case ".svg", ".png", ".jpg", ".jpeg", ".webp", ".gif", ".ico":
		return nil
	default:
		return fmt.Errorf("%s must be an SVG, PNG, JPEG, WebP, GIF, or ICO image", name)
	}
}

// directoriesOverlap reports whether either directory is equal to or contains the other.
func directoriesOverlap(left, right string) bool {
	return pathutil.Contains(left, right) || pathutil.Contains(right, left)
}

// validateNavigation checks parent paths and unique direct-child names in each sibling list.
func validateNavigation(order map[string][]string) error {
	for parent, children := range order {
		if parent != "/" && !validNavigationPath(parent) {
			return fmt.Errorf("navigation[%q] must be / or a canonical folder path", parent)
		}
		seen := make(map[string]bool, len(children))
		for _, child := range children {
			if !validNavigationSegment(child) {
				return fmt.Errorf("navigation[%q] contains invalid child %q (expected a single path segment)", parent, child)
			}
			if seen[child] {
				return fmt.Errorf("navigation[%q] contains duplicate child %q", parent, child)
			}
			seen[child] = true
		}
	}
	return nil
}

// validNavigationPath reports whether a configured folder path is canonical and relative.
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

// validNavigationSegment reports whether a child name is a single, unambiguous path segment.
func validNavigationSegment(segment string) bool {
	if segment == "" || segment == "." || segment == ".." {
		return false
	}
	return segment == strings.TrimSpace(segment) && !strings.ContainsAny(segment, `/\`)
}
