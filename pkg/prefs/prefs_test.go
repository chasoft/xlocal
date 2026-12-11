package prefs

import (
	"path/filepath"
	"testing"

	"github.com/peterldowns/testy/assert"
)

func TestRoundtripAndNormalize(t *testing.T) {
	t.Parallel()

	assert.Equal(t, ".go", NormalizeSuffix("go"))
	assert.Equal(t, ".test", NormalizeSuffix(" .TEST "))
	assert.Equal(t, "", NormalizeSuffix("   "))

	p := filepath.Join(t.TempDir(), "prefs.yaml")
	assert.NoError(t, SaveTo(p, Prefs{DefaultSuffix: "go"}))
	loaded, err := LoadFrom(p)
	assert.NoError(t, err)
	assert.Equal(t, ".go", loaded.DefaultSuffix)
}

func TestInferSuffixFromAliases(t *testing.T) {
	t.Parallel()

	assert.Equal(t, ".go", InferSuffixFromAliases([]string{"anh.go", "dev.go", "api.test"}))
	assert.Equal(t, ".test", InferSuffixFromAliases([]string{"https://app.test"}))
	assert.Equal(t, "", InferSuffixFromAliases([]string{"barename"}))
}
