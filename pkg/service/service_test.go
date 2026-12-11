package service

import (
	"strings"
	"testing"

	"github.com/peterldowns/testy/assert"
)

func TestRenderSystemdUnit(t *testing.T) {
	t.Parallel()

	unit := RenderSystemdUnit("/usr/local/bin/localias", "")
	assert.True(t, strings.Contains(unit, "ExecStart=/usr/local/bin/localias run"))
	assert.True(t, strings.Contains(unit, "WantedBy=default.target"))

	unitWithCfg := RenderSystemdUnit("/usr/local/bin/localias", "/tmp/my config/localias.yaml")
	assert.True(t, strings.Contains(unitWithCfg, `ExecStart=/usr/local/bin/localias --configfile "/tmp/my config/localias.yaml" run`))
}

func TestRenderLaunchdPlist(t *testing.T) {
	t.Parallel()

	plist := RenderLaunchdPlist("/usr/local/bin/localias", "/tmp/localias.yaml", "/tmp/daemon.log")
	assert.True(t, strings.Contains(plist, "<string>com.localias.proxy</string>"))
	assert.True(t, strings.Contains(plist, "<string>/usr/local/bin/localias</string>"))
	assert.True(t, strings.Contains(plist, "<string>--configfile</string>"))
	assert.True(t, strings.Contains(plist, "<string>/tmp/localias.yaml</string>"))
	assert.True(t, strings.Contains(plist, "<string>run</string>"))
	assert.True(t, strings.Contains(plist, "<string>/tmp/daemon.log</string>"))
}
