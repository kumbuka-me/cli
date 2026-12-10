# Kumbuka CLI

`kumbuka-cli` contains the offline and project-oriented tooling for [Kumbuka](https://github.com/kumbuka-me/kumbuka).

The Kumbuka server and CLI are intentionally separate binaries:

- `kumbuka` runs the PostgreSQL-backed web application.
- `kumbuka-cli` builds static sites, creates Git-friendly mirrors, and manages static-site plugin dependencies.

## Commands

```sh
kumbuka-cli build --help
kumbuka-cli serve --help
kumbuka-cli mirror --help
kumbuka-cli plugins --help
```

Build a static site:

```sh
kumbuka-cli build --config kumbuka-site.yaml
```

Plugins can publish passive SVGs during the build through the generic SDK artifact API. The CLI writes content-addressed images under `assets/rendered/`; only plugin content that explicitly requests browser interactivity needs a browser renderer at viewing time. No Node.js or Chromium installation is required by CLI users.

Preview a local site with automatic rebuilds and browser reloads:

```sh
kumbuka-cli serve --config kumbuka-site.yaml
```

By default, `serve` listens on `127.0.0.1:8000`, builds the site before serving, and watches Markdown, configuration, assets, and the plugin dependency file for changes.
Successful rebuilds reload connected browsers. A failed rebuild leaves the last successfully generated site available.
The preview retains the site's configured URL path (such as `/docs/`) and uses the local server as its origin, including for browser plugins. Restart the server after changing the configured site URL path.

```sh
kumbuka-cli serve --listen-address 127.0.0.1:9000
kumbuka-cli serve --no-build --no-watch
```

`--no-build` serves existing generated files; it does not rewrite URLs or plugin frame policies, so use the default build-enabled mode for an accurate preview. The preview server is intended for local development, not production hosting.
Manage the project's `.kumbukaplugins` file:

```sh
kumbuka-cli plugins list
kumbuka-cli plugins sync
kumbuka-cli plugins add \
  --id com.example.chart \
  --repository example/kumbuka-chart \
  --plugin-version 2.3.0
kumbuka-cli plugins remove --id com.example.chart
```

Create a Markdown mirror of a Kumbuka database:

```sh
kumbuka-cli mirror \
  --database-url 'postgres://USER:PASS@HOST:5432/kumbuka?sslmode=disable' \
  --output kumbuka-mirror
```

## Navigation

Without `nav`, Kumbuka discovers Markdown pages from the filesystem. To customize labels, nesting, and order, use the MkDocs-style `nav` list in `kumbuka-site.yaml`:

```yaml
nav:
  - Getting Started: getting-started.md
  - Installation:
      - Docker: installation/docker.md
      - Kubernetes: installation/kubernetes.md
  - Configuration: configuration.md
  - Development:
      - Plugins:
          - SDK: development/plugins/sdk.md
```

Paths are relative to `source_dir` and include `.md`. Labels are optional: a plain filename uses the page title. Lists represent nested sections, and pages can be grouped independently of their actual directory structure. Unlisted pages are generated and searchable, but omitted from navigation. The build rejects duplicate pages and missing files. To attach children to a page, use `- page: ...` with `title:` and `children:`.

Legacy `.toml` site configurations continue to load when explicitly passed through `--config`; YAML is the default for new sites. Themes are YAML-only: any custom theme `.toml` file must be converted to `.yaml`.

Kumbuka's database-backed wiki manages its own navigation through **Administration → Navigation**.

## Custom stylesheets

Static navigation defaults to regular links (400), medium sections and actions (500), and semibold active links (600). To override these or other styles, add an optional stylesheet in `kumbuka-site.yaml`:

```yaml
assets_dir: assets
custom_css: assets/custom.css
```

Paths are relative to the configuration file. The stylesheet is copied into the site and loaded after built-in and plugin styles on every page, including search and 404 pages. `serve` watches it for changes. A missing file fails the build.

For example, `assets/custom.css` can contain:

```css
:root {
  --nav-link-weight: 500;
  --nav-section-weight: 600;
  --nav-action-weight: 600;
  --nav-active-weight: 700;
}
```

Links include page links in sidebar and top navigation. Sections include folder labels and the documentation label. Actions include navigation controls and header external links. Active links retain their background/color indicators.
Custom CSS can also override colors, typography, spacing, and other selectors; these four navigation variables are the documented weight controls.

Files inside `assets_dir` keep their relative paths under `assets/`; files inside `source_dir` keep their source-relative paths. Other stylesheet files are copied to `assets/<filename>`. Keep fonts and images alongside the stylesheet inside `assets_dir` (or `source_dir`) so relative CSS `url(...)` references are copied too.
Omit `custom_css` to use the defaults.

## Development

The CLI consumes reusable runtime packages from `github.com/kumbuka-me/kumbuka/pkg/...` while keeping all CLI-specific implementations under `internal/`.

For local development of an unreleased Kumbuka server change, make sure **both** repositories are included in the same Go workspace. Otherwise, the CLI uses the released `github.com/kumbuka-me/kumbuka` version pinned in `go.mod`, which may not include the latest navigation API. From the directory containing both checkouts:

```sh
if [ -f go.work ]; then
  go work use ./kumbuka ./cli
else
  go work init ./kumbuka ./cli
fi
```

Then verify the local source is selected and run the checks from the CLI repository:

```sh
cd cli
go list -m -f '{{.Dir}}' github.com/kumbuka-me/kumbuka
make vet
make test
```

Do not commit a temporary `replace` directive. When releasing the CLI independently, update its pinned Kumbuka dependency to a version containing the navigation API.

## License

Licensed under the [Apache License 2.0](./LICENSE).

## Source-backed code blocks

Use `source="..."` after a fenced code block language to render an existing text file with any enabled renderer:

````markdown
```openapi source="docs/openapi.yaml"
```

```mermaid source="docs/architecture.mmd"
```
````

Paths are relative to the site configuration directory, not the Markdown page. The optional `file:` prefix is equivalent. No additional source list is needed. Only use trusted project checkouts: non-hidden regular files inside the configuration directory may be published by Markdown authors. Do not build untrusted Markdown in a checkout containing credentials or other private files. Absolute paths, traversal, hidden paths, symlinks and generated output are rejected. Each source must be UTF-8 text (up to 256 KiB), and the fence body must be empty. The preview watcher discovers local source references and rebuilds when they change.
