package site

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalSourceResolver(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "docs", "content"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "docs", "openapi.yaml"), []byte("openapi: 3.1.0"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "docs", "content", "index.md"), []byte("# API\n\n```openapi source=\"docs/openapi.yaml\"\n```\n"), 0600))
	config := Config{ProjectRoot: root, SourceDir: filepath.Join(root, "docs", "content"), OutputDir: filepath.Join(root, "site")}
	resolve := localSourceResolver(config)
	t.Run("project relative file", func(t *testing.T) {
		content, err := resolve(context.Background(), "docs/openapi.yaml")
		require.NoError(t, err)
		assert.Equal(t, "openapi: 3.1.0", content)
		assert.Contains(t, SourceWatchPaths(config), filepath.Join(root, "docs", "openapi.yaml"))
	})
	t.Run("unauthorized paths", func(t *testing.T) {
		for _, path := range []string{"../secret", "/etc/passwd", ".env", "site/output.yaml", "https://example.test/file", "docs/missing"} {
			_, err := resolve(context.Background(), path)
			require.Error(t, err, path)
		}
	})
	t.Run("symlink", func(t *testing.T) {
		require.NoError(t, os.Symlink(filepath.Join(root, "docs", "openapi.yaml"), filepath.Join(root, "link.yaml")))
		_, err := resolve(context.Background(), "link.yaml")
		require.Error(t, err)
	})
}
