package site

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"slices"
	"strings"

	"github.com/kumbuka-me/cli/internal/stagedwrite"
	"github.com/kumbuka-me/kumbuka/pkg/domain"
	"github.com/kumbuka-me/kumbuka/pkg/icons"
	md "github.com/kumbuka-me/kumbuka/pkg/markdown"
	"github.com/kumbuka-me/kumbuka/pkg/navigation"
	"github.com/kumbuka-me/kumbuka/pkg/plugincap"
	"github.com/kumbuka-me/kumbuka/pkg/renderartifact"
	"github.com/kumbuka-me/kumbuka/pkg/themes"
)

// builder converts Markdown files into one read-only static site.
type builder struct {
	// appFS contains the browser runtime assets published into generated sites.
	appFS fs.FS
	// renderer optionally supplies an externally owned plugin-aware renderer.
	renderer *md.Renderer
}

// buildResult summarizes one completed static build.
type buildResult struct {
	// pages is the number of generated source pages.
	pages int
	// outputDir is the final destination reported to the caller.
	outputDir string
}

// sourcePage contains one discovered Markdown page and its generated data.
type sourcePage struct {
	// SourcePath is the slash-separated Markdown path relative to SourceDir.
	SourcePath string
	// Route is the directory-style public route without leading or trailing slashes.
	Route string
	// Title is the discovered or derived page title.
	Title string
	// Markdown contains the original source text.
	Markdown string
	// HasTitleHeading reports whether Markdown already supplied its page H1.
	HasTitleHeading bool
	// HTML is the processed rendered body inserted into the page template.
	HTML template.HTML
	// Contents contains rendered headings used by the page contents navigation.
	Contents []md.Heading
	// SearchText is normalized rendered text stored in the browser search index.
	SearchText string
}

// searchEntry is one browser-side static search document.
type searchEntry struct {
	// Title is the page title shown in search results.
	Title string `json:"title"`
	// URL is the generated public page URL.
	URL string `json:"url"`
	// Text is normalized rendered page text used for matching and summaries.
	Text string `json:"text"`
}

// viewData contains the shared data rendered by static site templates.
type viewData struct {
	// LogoURL is the published site logo URL.
	LogoURL string
	// FaviconURL is the published modern favicon URL.
	FaviconURL string
	// FaviconICOURL is the published legacy favicon URL.
	FaviconICOURL string
	// CustomCSSURL is the published custom stylesheet URL.
	CustomCSSURL string
	// SiteName is the configured documentation title.
	SiteName string
	// Footer is optional plain text displayed below generated pages.
	Footer string
	// SiteURL is the configured published site URL.
	SiteURL string
	// BasePath is the normalized public URL prefix.
	BasePath string
	// Language is the generated page content language.
	Language string
	// Title is the current page title.
	Title string
	// ActiveTheme is the configured initial theme name.
	ActiveTheme string
	// NavigationStyle is the configured desktop layout.
	NavigationStyle domain.NavigationStyle
	// NavigationDensity is the configured navigation spacing.
	NavigationDensity domain.NavigationDensity
	// SidebarWidth is the configured desktop sidebar width in pixels.
	SidebarWidth int
	// ExpandContentWhenHidden reports whether hidden navigation or page contents should release layout space.
	ExpandContentWhenHidden bool
	// ThemeData is the serialized theme catalog embedded for browser switching.
	ThemeData template.JS
	// PluginModules is the serialized browser plugin module catalog.
	PluginModules template.JS
	// CurrentRoute identifies the current page for active navigation state.
	CurrentRoute string
	// Navigation is the page-specific navigation tree.
	Navigation []navigation.Node
	// HTML is the trusted renderer output inserted into the page layout.
	HTML template.HTML
	// PageContents contains headings shown in the page contents navigation.
	PageContents []md.Heading
	// ExternalLinks contains normalized configured top-bar links.
	ExternalLinks []domain.ExternalLink
}

// buildPlan contains validated and precomputed state shared by one build.
type buildPlan struct {
	// config is the validated configuration for the staged output directory.
	config Config
	// basePath is the normalized public URL prefix.
	basePath string
	// pages contains all discovered Markdown sources in deterministic order.
	pages []sourcePage
	// routesBySource maps source Markdown paths to generated routes.
	routesBySource map[string]string
	// wikiTargets maps unambiguous normalized wiki-link targets to routes.
	wikiTargets map[string]string
	// navigationPages is the flat navigation input derived from pages.
	navigationPages []navigation.Page
	// navigationOrder holds resolved ordering positions for page and folder routes.
	navigationOrder map[string]int
	// navigationTree is the hierarchy exposed to page-scoped plugin capabilities.
	navigationTree []navigation.Node
	// themeData is the serialized theme catalog embedded into generated pages.
	themeData template.JS
}

// renderedPage contains one processed page body plus search and contents data.
type renderedPage struct {
	// html is the rewritten static page body.
	html string
	// searchText is normalized text extracted from html.
	searchText string
	// contents contains headings retained for the page contents navigation.
	contents []md.Heading
}

// newBuilder constructs the filesystem-backed static site builder.
func newBuilder(appFS fs.FS) *builder {
	return &builder{appFS: appFS}
}

// build renders all configured Markdown files into staged output and replaces the destination after a complete build.
func (b *builder) build(ctx context.Context, config Config) (buildResult, error) {
	config = normalizeConfig(config)
	if err := validateConfig(config); err != nil {
		return buildResult{}, err
	}

	outputDir := config.OutputDir
	var result buildResult
	err := stagedwrite.ReplaceDirectory(outputDir, func(staging string) error {
		stagedConfig := config
		stagedConfig.OutputDir = staging

		built, err := b.buildInto(ctx, stagedConfig)
		if err != nil {
			return err
		}
		result = built
		return nil
	})
	if err != nil {
		return buildResult{}, err
	}

	result.outputDir = outputDir
	return result, nil
}

// buildInto renders one site into an empty staging directory.
func (b *builder) buildInto(ctx context.Context, config Config) (buildResult, error) {
	plan, err := planBuild(config)
	if err != nil {
		return buildResult{}, err
	}

	renderer, owned, err := b.rendererForBuild(ctx, config.PluginsFile, plan.pages)
	if err != nil {
		return buildResult{}, err
	}
	if owned {
		defer func() { _ = renderer.Close(context.Background()) }()
	}

	iconCatalog := renderer.IconCatalog()
	if err := validateExternalLinkIcons(plan.config.ExternalLinks, iconCatalog); err != nil {
		return buildResult{}, err
	}
	templates, err := parseTemplates(plan.basePath, iconCatalog)
	if err != nil {
		return buildResult{}, err
	}

	branding, err := b.prepareOutput(ctx, plan.config, plan.basePath, renderer)
	if err != nil {
		return buildResult{}, err
	}
	pluginModules, err := pluginModulesJSON(renderer, publicURLPath(plan.basePath, "plugins"))
	if err != nil {
		return buildResult{}, err
	}

	common := commonViewData(plan, branding)
	common.PluginModules = pluginModules
	searchIndex, err := renderPages(ctx, renderer, iconCatalog, templates, plan, common)
	if err != nil {
		return buildResult{}, err
	}
	if err := writeSupportFiles(templates, plan, common, searchIndex); err != nil {
		return buildResult{}, err
	}

	return buildResult{pages: len(plan.pages), outputDir: plan.config.OutputDir}, nil
}

// rendererForBuild returns the injected renderer or creates a project-scoped renderer owned by this build.
func (b *builder) rendererForBuild(ctx context.Context, filename string, pages []sourcePage) (*md.Renderer, bool, error) {
	if b.renderer != nil {
		return b.renderer, false, nil
	}

	renderer, err := projectRenderer(ctx, filename, pages)
	if err != nil {
		return nil, false, err
	}
	return renderer, true, nil
}

// planBuild prepares immutable state used by rendering after configuration validation has completed.
func planBuild(config Config) (buildPlan, error) {
	themeData, err := loadThemeData(config.Theme)
	if err != nil {
		return buildPlan{}, err
	}

	pages, err := discoverPages(config.SourceDir)
	if err != nil {
		return buildPlan{}, err
	}
	if len(pages) == 0 {
		return buildPlan{}, fmt.Errorf("no Markdown files found in %s", config.SourceDir)
	}
	if !hasHomePage(pages) {
		return buildPlan{}, fmt.Errorf("%s must contain index.md for the site home page", config.SourceDir)
	}

	basePath, err := staticBasePath(config.SiteURL)
	if err != nil {
		return buildPlan{}, err
	}

	routesBySource, wikiTargets := indexPages(pages)
	navigationPages := buildNavigationPages(pages)
	navigationOrder, err := resolveNavigationOrder(config.Navigation, navigationPages)
	if err != nil {
		return buildPlan{}, err
	}
	return buildPlan{
		config:          config,
		basePath:        basePath,
		pages:           pages,
		routesBySource:  routesBySource,
		wikiTargets:     wikiTargets,
		navigationPages: navigationPages,
		navigationOrder: navigationOrder,
		navigationTree:  navigation.Build(navigationPages, navigation.Options{Order: navigationOrder}),
		themeData:       themeData,
	}, nil
}

// loadThemeData validates the selected theme and serializes the available theme catalog.
func loadThemeData(theme string) (template.JS, error) {
	availableThemes, err := themes.Load(themes.Files, "")
	if err != nil {
		return "", err
	}
	if _, found := themes.Find(availableThemes, theme); !found {
		return "", fmt.Errorf("unknown theme %q", theme)
	}

	data, err := json.Marshal(availableThemes)
	if err != nil {
		return "", err
	}

	return template.JS(data), nil
}

// buildNavigationPages converts discovered source pages into navigation inputs.
func buildNavigationPages(pages []sourcePage) []navigation.Page {
	navigationPages := make([]navigation.Page, 0, len(pages))
	for _, page := range pages {
		if page.Route == "" {
			continue
		}
		navigationPages = append(navigationPages, navigation.Page{Slug: page.Route, Title: page.Title})
	}

	return navigationPages
}

// resolveNavigationOrder resolves ordered sibling lists into the shared tree's position map.
func resolveNavigationOrder(configured map[string][]string, pages []navigation.Page) (map[string]int, error) {
	if len(configured) == 0 {
		return nil, nil
	}

	available := make(map[string]bool)
	for _, page := range pages {
		parts := strings.Split(page.Slug, "/")
		for length := 1; length <= len(parts); length++ {
			available[strings.Join(parts[:length], "/")] = true
		}
	}

	order := make(map[string]int)
	for parent, children := range configured {
		if parent != "/" && !available[parent] {
			return nil, fmt.Errorf("navigation[%q] does not match a page or folder", parent)
		}
		for position, child := range children {
			route := child
			if parent != "/" {
				route = parent + "/" + child
			}
			if !available[route] {
				return nil, fmt.Errorf("navigation[%q] refers to missing child %q", parent, child)
			}
			order[route] = position
		}
	}
	return order, nil
}

// commonViewData assembles template data shared by every generated page.
func commonViewData(plan buildPlan, branding brandingData) viewData {
	return viewData{
		LogoURL:                 branding.LogoURL,
		FaviconURL:              branding.FaviconURL,
		FaviconICOURL:           branding.FaviconICOURL,
		CustomCSSURL:            branding.CustomCSSURL,
		SiteName:                plan.config.SiteName,
		Footer:                  plan.config.Footer,
		SiteURL:                 plan.config.SiteURL,
		BasePath:                plan.basePath,
		Language:                plan.config.Language,
		ActiveTheme:             plan.config.Theme,
		NavigationStyle:         plan.config.NavigationStyle,
		NavigationDensity:       plan.config.NavigationDensity,
		SidebarWidth:            plan.config.SidebarWidth,
		ExpandContentWhenHidden: plan.config.ExpandContentWhenHidden,
		ThemeData:               plan.themeData,
		ExternalLinks:           slices.Clone(plan.config.ExternalLinks),
	}
}

// renderPages renders each discovered source page and builds the static search index.
func renderPages(
	ctx context.Context,
	renderer *md.Renderer,
	iconCatalog *icons.Catalog,
	templates siteTemplates,
	plan buildPlan,
	common viewData,
) ([]searchEntry, error) {
	searchIndex := make([]searchEntry, 0, len(plan.pages))
	for index := range plan.pages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		page := &plan.pages[index]
		if err := validateWikiLinks(*page, plan.wikiTargets); err != nil {
			return nil, err
		}

		rendered, err := renderPage(ctx, renderer, iconCatalog, *page, plan)
		if err != nil {
			return nil, err
		}
		page.HTML = template.HTML(rendered.html)
		page.SearchText = rendered.searchText
		page.Contents = rendered.contents

		data := pageViewData(common, *page, plan.navigationPages, plan.navigationOrder)
		if err := writeTemplate(templates.page, outputFilename(plan.config.OutputDir, page.Route), data); err != nil {
			return nil, err
		}

		searchIndex = append(searchIndex, searchEntry{
			Title: page.Title,
			URL:   pageURL(plan.basePath, page.Route),
			Text:  page.SearchText,
		})
	}

	return searchIndex, nil
}

// renderPage renders one source page with shared Markdown functions and static URL rewriting.
func renderPage(
	ctx context.Context,
	renderer *md.Renderer,
	iconCatalog *icons.Catalog,
	page sourcePage,
	plan buildPlan,
) (renderedPage, error) {
	options := md.DefaultOptions()
	options.RoutePrefix = plan.basePath
	resolveWiki := func(target string) string {
		normalized := md.Slug(target)
		if route, found := plan.wikiTargets[normalized]; found {
			return routeSuffix(route)
		}
		return routeSuffix(normalized)
	}

	children := plan.navigationTree
	if page.Route != "" {
		children = navigation.Children(plan.navigationTree, page.Route)
	}
	pageNavigation := plugincap.Navigation(children, plan.basePath)
	capabilities := plugincap.Capabilities(nil, pageNavigation, plan.basePath, iconCatalog)
	capabilities["artifacts.put"] = renderartifact.FileCapability(plan.config.OutputDir, plan.basePath)
	// Every static artifact is produced by the selected plugin through this generic host capability.
	rendered, err := renderer.RenderPageResolvedWithFunctions(
		page.Markdown,
		resolveWiki,
		options,
		md.Functions{Context: ctx, Capabilities: capabilities},
	)
	if err != nil {
		return renderedPage{}, fmt.Errorf("render %s: %w", page.SourcePath, err)
	}

	html, searchText, err := processRenderedHTML(
		rendered.HTML,
		page.SourcePath,
		page.HasTitleHeading,
		plan.routesBySource,
		plan.basePath,
	)
	if err != nil {
		return renderedPage{}, fmt.Errorf("rewrite %s: %w", page.SourcePath, err)
	}

	contents := rendered.Contents
	if page.HasTitleHeading && len(contents) > 0 && contents[0].Level == 1 {
		contents = contents[1:]
	}

	return renderedPage{html: html, searchText: searchText, contents: contents}, nil
}

// pageViewData adds page-specific values to the shared static template data.
func pageViewData(common viewData, page sourcePage, navigationPages []navigation.Page, order map[string]int) viewData {
	data := common
	data.Title = page.Title
	data.CurrentRoute = page.Route
	data.Navigation = navigation.Build(navigationPages, navigation.Options{
		ActiveSlug: page.Route,
		Expanded:   expandedPrefixes(page.Route),
		Order:      order,
	})
	data.HTML = page.HTML
	data.PageContents = page.Contents
	return data
}

// writeSupportFiles writes the static search page, error page, search index, and sitemap.
func writeSupportFiles(templates siteTemplates, plan buildPlan, common viewData, searchIndex []searchEntry) error {
	slices.SortFunc(searchIndex, compareSearchEntries)
	if err := writeJSON(outputFile(plan.config.OutputDir, "search-index.json"), searchIndex); err != nil {
		return err
	}
	if err := writeSearchPage(templates.search, plan, common); err != nil {
		return err
	}
	if err := writeNotFoundPage(templates.notFound, plan, common); err != nil {
		return err
	}
	if err := writeSitemap(plan.config, plan.pages); err != nil {
		return err
	}
	return writeRobots(plan.config)
}

// writeSearchPage renders the browser-side static search page.
func writeSearchPage(tmpl *template.Template, plan buildPlan, common viewData) error {
	data := common
	data.Title = "Search"
	data.Navigation = navigation.Build(plan.navigationPages, navigation.Options{Order: plan.navigationOrder})
	return writeTemplate(tmpl, outputFile(plan.config.OutputDir, "search", "index.html"), data)
}

// writeNotFoundPage renders the static 404 page.
func writeNotFoundPage(tmpl *template.Template, plan buildPlan, common viewData) error {
	data := common
	data.Title = "Page not found"
	data.Navigation = navigation.Build(plan.navigationPages, navigation.Options{Order: plan.navigationOrder})
	return writeTemplate(tmpl, outputFile(plan.config.OutputDir, "404.html"), data)
}

// BuildWithRenderer builds a site with the caller-owned renderer and its active plugin registry.
func BuildWithRenderer(ctx context.Context, appFS fs.FS, config Config, renderer *md.Renderer) error {
	if renderer == nil {
		return fmt.Errorf("site renderer is required")
	}
	b := newBuilder(appFS)
	b.renderer = renderer
	_, err := b.build(ctx, config)
	return err
}
