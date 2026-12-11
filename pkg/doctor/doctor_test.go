package doctor

import (
	"strings"
	"testing"

	"github.com/peterldowns/testy/assert"

	"github.com/peterldowns/localias/pkg/config"
	"github.com/peterldowns/localias/pkg/hostctl"
	"github.com/peterldowns/localias/pkg/sys"
)

func TestDiffHosts(t *testing.T) {
	t.Parallel()

	entries := []config.Entry{
		{Alias: "anh.go", Port: 3512},
		{Alias: "http://dev.test", Port: 5173},
	}
	listed := map[string][]*hostctl.Line{
		"/etc/hosts": {
			{Entry: &hostctl.Entry{IPAddress: "127.0.0.1", Aliases: []string{"anh.go"}}},
			{Entry: &hostctl.Entry{IPAddress: "127.0.0.1", Aliases: []string{"stale.test"}}},
		},
	}

	missing, extra := diffHosts(entries, listed)
	assert.Equal(t, []string{"dev.test"}, missing)
	assert.Equal(t, []string{"stale.test"}, extra)
}

func TestCheckSuffixes(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{
		Entries: []config.Entry{
			{Alias: "good.test", Port: 3000},
			{Alias: "bad.dev", Port: 4000},
		},
	}
	c := checkSuffixes(cfg, sys.EnvInfo{OS: "linux"})
	assert.Equal(t, StatusFail, c.Status)
	assert.True(t, strings.Contains(c.Detail, "bad.dev"))

	okCfg := &config.Config{
		Entries: []config.Entry{
			{Alias: "anh.go", Port: 3512},
			{Alias: "app.test", Port: 5173},
		},
	}
	c2 := checkSuffixes(okCfg, sys.EnvInfo{OS: "linux"})
	assert.Equal(t, StatusPass, c2.Status)
}

func TestTroubleshootingTopicsPrefilled(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{
		Path: "/tmp/localias.yaml",
		Entries: []config.Entry{
			{Alias: "anh.go", Port: 3512},
		},
	}
	topics := TroubleshootingTopics(cfg, sys.EnvInfo{OS: "linux", ExecutablePath: "/usr/local/bin/localias"})
	assert.True(t, len(topics) >= 6)

	var foundVite bool
	for _, topic := range topics {
		if topic.ID == "vite-astro" {
			foundVite = true
			assert.True(t, strings.Contains(topic.Fix, `"anh.go"`))
			assert.True(t, strings.Contains(topic.Fix, `".go"`))
		}
	}
	assert.True(t, foundVite)
}

func TestNeedsSetup(t *testing.T) {
	t.Parallel()

	r := Report{
		Checks: []Check{
			{ID: "setcap", Status: StatusFail},
		},
	}
	assert.True(t, r.NeedsSetup(2))

	r2 := Report{
		DaemonPID: 0,
		Checks: []Check{
			{ID: "setcap", Status: StatusPass},
		},
	}
	assert.True(t, r2.NeedsSetup(0))
	assert.False(t, r2.NeedsSetup(1))
}
