package mirror

import (
	"testing"

	appkitlogging "github.com/containeroo/appkit/logging"
	"github.com/containeroo/tinyflags"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFlags(t *testing.T) {
	t.Parallel()

	flags := tinyflags.NewFlagSet("kumbuka mirror", tinyflags.ContinueOnError)
	resolve := BindFlags(flags)

	require.NoError(t, flags.Parse([]string{
		"--database-url", "postgres://user:pass@localhost/kumbuka",
		"--output", "snapshot",
		"--log-format=json",
	}))

	config := resolve()
	assert.Equal(t, "postgres://user:pass@localhost/kumbuka", config.DatabaseURL.Reveal())
	assert.Equal(t, "[REDACTED]", flags.Overrides().Values()["database-url"])
	assert.Equal(t, "snapshot", config.OutputDir)
	assert.Equal(t, appkitlogging.LogFormatJSON, config.LogFormat)
}
