package service

import (
	"strings"
	"testing"

	"github.com/peterldowns/testy/assert"
)

func TestRenderSystemdUnit(t *testing.T) {
	t.Parallel()

	unit := RenderSystemdUnit("/usr/local/bin/xlocal", "")
	assert.True(t, strings.Contains(unit, "ExecStart=/usr/local/bin/xlocal run"))
	assert.True(t, strings.Contains(unit, "WantedBy=default.target"))

	unitWithCfg := RenderSystemdUnit("/usr/local/bin/xlocal", "/tmp/my config/xlocal.yaml")
	assert.True(t, strings.Contains(unitWithCfg, `ExecStart=/usr/local/bin/xlocal --configfile "/tmp/my config/xlocal.yaml" run`))

	unitWithLog := RenderSystemdUnitWithLog("/usr/local/bin/xlocal", "", "/tmp/daemon.log")
	assert.True(t, strings.Contains(unitWithLog, "StandardOutput=append:/tmp/daemon.log"))
	assert.True(t, strings.Contains(unitWithLog, "StandardError=append:/tmp/daemon.log"))
}

func TestRenderLaunchdPlist(t *testing.T) {
	t.Parallel()

	plist := RenderLaunchdPlist("/usr/local/bin/xlocal", "/tmp/xlocal.yaml", "/tmp/daemon.log")
	assert.True(t, strings.Contains(plist, "<string>com.chasoft.xlocal</string>"))
	assert.True(t, strings.Contains(plist, "<string>/usr/local/bin/xlocal</string>"))
	assert.True(t, strings.Contains(plist, "<string>--configfile</string>"))
	assert.True(t, strings.Contains(plist, "<string>/tmp/xlocal.yaml</string>"))
	assert.True(t, strings.Contains(plist, "<string>run</string>"))
	assert.True(t, strings.Contains(plist, "<string>/tmp/daemon.log</string>"))
}
