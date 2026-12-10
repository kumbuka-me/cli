package site

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	md "github.com/kumbuka-me/kumbuka/pkg/markdown"
)

// localSourcePath validates a project-relative source path without accessing the filesystem.
func localSourcePath(config Config, reference string) (string, string, error) {
	reference = strings.TrimPrefix(reference, "file:")
	if !fs.ValidPath(reference) || reference == "." || strings.ContainsAny(reference, "\\:") {
		return "", "", errors.New("invalid project source path")
	}
	for _, part := range strings.Split(reference, "/") {
		if strings.HasPrefix(part, ".") {
			return "", "", errors.New("hidden project source paths are not allowed")
		}
	}
	root := config.ProjectRoot
	if root == "" {
		root = "."
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", "", err
	}
	target := filepath.Join(absolute, filepath.FromSlash(reference))
	outputDir := config.publishedOutputDir
	if outputDir == "" {
		outputDir = config.OutputDir
	}
	if outputDir != "" {
		output, err := filepath.Abs(outputDir)
		if err != nil {
			return "", "", err
		}
		rel, err := filepath.Rel(output, target)
		if err == nil && filepath.IsLocal(rel) {
			return "", "", errors.New("source cannot reference generated output")
		}
	}
	return absolute, reference, nil
}

// localSourceResolver opens a bounded regular file within the trusted project root.
func localSourceResolver(config Config) md.SourceResolver {
	return func(ctx context.Context, reference string) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		rootPath, path, err := localSourcePath(config, reference)
		if err != nil {
			return "", err
		}
		root, err := os.OpenRoot(rootPath)
		if err != nil {
			return "", errors.New("project source root unavailable")
		}
		defer root.Close() // nolint:errcheck
		if err := rejectSourceSymlinks(root, path); err != nil {
			return "", err
		}
		file, err := root.Open(path)
		if err != nil {
			return "", errors.New("project source unavailable")
		}
		defer file.Close() // nolint:errcheck
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > md.MaxSourceBytes {
			return "", errors.New("project source must be a bounded regular file")
		}
		data, err := io.ReadAll(io.LimitReader(file, md.MaxSourceBytes+1))
		if err != nil || len(data) > md.MaxSourceBytes {
			return "", errors.New("project source exceeds size limit or could not be read")
		}
		return string(data), nil
	}
}

// rejectSourceSymlinks rejects symlinks and non-regular final entries before opening.
func rejectSourceSymlinks(root *os.Root, path string) error {
	current := ""
	parts := strings.Split(path, "/")
	for index, part := range parts {
		current = filepath.Join(current, part)
		info, err := root.Lstat(current)
		if err != nil {
			return errors.New("project source unavailable")
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("symlink source paths are not allowed")
		}
		if index == len(parts)-1 && !info.Mode().IsRegular() {
			return errors.New("project source must be a regular file")
		}
	}
	return nil
}

// SourceWatchPaths returns valid project-local file references found in Markdown pages.
func SourceWatchPaths(config Config) []string {
	var paths []string
	pages, err := discoverPages(config.SourceDir)
	if err != nil {
		return nil
	}
	for _, page := range pages {
		for _, reference := range md.SourceReferences(page.Markdown) {
			root, path, err := localSourcePath(config, reference)
			if err == nil {
				paths = append(paths, safeSourceWatchPath(root, path))
			}
		}
	}
	return paths
}

// safeSourceWatchPath stops at the first missing or symlink component to avoid following escapes.
func safeSourceWatchPath(root, path string) string {
	current := root
	for _, part := range strings.Split(path, "/") {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return current
		}
	}
	return current
}
