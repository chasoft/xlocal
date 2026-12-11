package sys

import (
	"testing"

	"github.com/peterldowns/testy/assert"
)

func TestParseGetcapOutput(t *testing.T) {
	t.Parallel()

	assert.True(t, parseGetcapOutput("/usr/local/bin/localias cap_net_bind_service=ep"))
	assert.True(t, parseGetcapOutput("/usr/local/bin/localias = cap_net_bind_service+ep"))
	assert.True(t, parseGetcapOutput("/usr/local/bin/localias cap_net_bind_service=eip"))
	assert.False(t, parseGetcapOutput(""))
	assert.False(t, parseGetcapOutput("/usr/local/bin/localias"))
	assert.False(t, parseGetcapOutput("/usr/local/bin/localias cap_net_raw=ep"))
}

func TestParseSSOutput(t *testing.T) {
	t.Parallel()

	sample := `State  Recv-Q Send-Q Local Address:Port Peer Address:Port Process
LISTEN 0      511    127.0.0.1:5173     0.0.0.0:*          users:(("node",pid=12345,fd=21))
LISTEN 0      128    [::1]:3512         [::]:*             users:(("bun",pid=22222,fd=15))
LISTEN 0      4096   *:443              *:*                users:(("localias",pid=999,fd=9))
LISTEN 0      4096   127.0.0.1:5173     0.0.0.0:*
`
	listeners := parseSSOutput(sample)
	assert.Equal(t, 3, len(listeners))

	assert.Equal(t, 443, listeners[0].Port)
	assert.Equal(t, "localias", listeners[0].Process)
	assert.Equal(t, 999, listeners[0].PID)

	assert.Equal(t, 3512, listeners[1].Port)
	assert.Equal(t, "bun", listeners[1].Process)
	assert.Equal(t, 22222, listeners[1].PID)

	assert.Equal(t, 5173, listeners[2].Port)
	assert.Equal(t, "node", listeners[2].Process)
	assert.Equal(t, 12345, listeners[2].PID)
}

func TestParseLsofOutput(t *testing.T) {
	t.Parallel()

	sample := `COMMAND   PID  USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
node    39020 brian   23u  IPv6 0xb3abbd50442d943f      0t0  TCP [::1]:3000 (LISTEN)
nginx     512  root    6u  IPv4 0x1111111111111111      0t0  TCP *:80 (LISTEN)
`
	listeners := parseLsofOutput(sample)
	assert.Equal(t, 2, len(listeners))

	assert.Equal(t, 80, listeners[0].Port)
	assert.Equal(t, "nginx", listeners[0].Process)
	assert.Equal(t, 512, listeners[0].PID)

	assert.Equal(t, 3000, listeners[1].Port)
	assert.Equal(t, "node", listeners[1].Process)
	assert.Equal(t, 39020, listeners[1].PID)
}

func TestMergeFirefoxPolicy(t *testing.T) {
	t.Parallel()

	// Fresh file
	out, err := MergeFirefoxPolicy(nil)
	assert.NoError(t, err)
	assert.True(t, policyHasImportEnterpriseRoots(out))

	// Preserves existing unrelated policy keys
	existing := []byte(`{"policies":{"DisableTelemetry":true,"Certificates":{"Install":["extra.crt"]}}}`)
	out2, err := MergeFirefoxPolicy(existing)
	assert.NoError(t, err)
	assert.True(t, policyHasImportEnterpriseRoots(out2))
	assert.True(t, len(out2) > len(out))
}
