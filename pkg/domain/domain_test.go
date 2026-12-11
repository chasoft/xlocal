package domain

import (
	"testing"

	"github.com/peterldowns/testy/assert"
)

func TestParseAndValidate(t *testing.T) {
	t.Parallel()

	scheme, host, err := Parse("anh.go")
	assert.NoError(t, err)
	assert.Equal(t, "https", scheme)
	assert.Equal(t, "anh.go", host)

	scheme, host, err = Parse("HTTP://Dev.Test/")
	assert.NoError(t, err)
	assert.Equal(t, "http", scheme)
	assert.Equal(t, "dev.test", host)

	assert.Error(t, ValidateAlias(""))
	assert.Error(t, ValidateAlias("bad host.test"))
	assert.Error(t, ValidateAlias("anh.go:3000"))
	assert.Error(t, ValidateAlias("anh.go/api"))
	assert.Error(t, ValidateAlias("ftp://anh.go"))
	assert.Error(t, ValidateAlias(".leading.test"))
	assert.Error(t, ValidateAlias("trailing.test."))
}

func TestNormalizeAndDisplayURL(t *testing.T) {
	t.Parallel()

	norm, err := NormalizeAlias("https://App.Test", true)
	assert.NoError(t, err)
	assert.Equal(t, "app.test", norm)

	norm, err = NormalizeAlias("App.Test", false)
	assert.NoError(t, err)
	assert.Equal(t, "http://app.test", norm)

	assert.Equal(t, "https://anh.go", DisplayURL("anh.go"))
	assert.Equal(t, "http://anh.go", DisplayURL("http://anh.go"))
}

func TestInspectAdvisories(t *testing.T) {
	t.Parallel()

	a := Inspect("myapp.test", "linux")
	assert.Equal(t, AdvisoryOK, a.Level)
	assert.Equal(t, ".test", a.Suffix)

	a = Inspect("anh.go", "linux")
	assert.Equal(t, AdvisoryOK, a.Level)

	a = Inspect("myapp.dev", "linux")
	assert.Equal(t, AdvisoryDanger, a.Level)

	a = Inspect("myapp.app", "darwin")
	assert.Equal(t, AdvisoryDanger, a.Level)

	a = Inspect("myapp.local", "linux")
	assert.Equal(t, AdvisoryWarn, a.Level)

	a = Inspect("myapp.local", "darwin")
	assert.Equal(t, AdvisoryOK, a.Level)

	a = Inspect("example.com", "linux")
	assert.Equal(t, AdvisoryWarn, a.Level)

	a = Inspect("barename", "linux")
	assert.Equal(t, AdvisoryWarn, a.Level)
}
