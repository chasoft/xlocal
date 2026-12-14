package daemon

import (
	"errors"
	"os"

	"github.com/adrg/xdg"
	godaemon "github.com/sevlyar/go-daemon"

	"github.com/chasoft/xlocal/pkg/config"
	"github.com/chasoft/xlocal/pkg/server"
)

// Start will fork a daemon process that loops until it receives
// sigint/sigterm/sigabrt.
// Start will fork and start the daemon process, which will start the caddy
// server and the mdns server (if needed) to proxy routes based on the current
// configuration. It also starts an RPC server that will handle requests to
// reload the server with a new configuration or stop the servers and exit the
// daemon.
func Start(cfg *config.Config) error {
	if !godaemon.WasReborn() {
		// Validate config before forking so errors surface immediately to the caller.
		if _, _, err := cfg.CaddyJSON(); err != nil {
			return err
		}
		if err := Kill(); err != nil {
			return err
		}
	}
	cntxt := daemonContext()
	proc, err := cntxt.Reborn()
	if err != nil {
		return err
	}
	// parent process, after fork succeeds just exit
	if proc != nil {
		return nil
	}
	defer func() {
		_ = cntxt.Release()
	}()
	// child (daemon) process: start Caddy & mDNS here so the parent never
	// races on ports 80/443, then wait for an exit signal.
	instance := &server.Server{Config: cfg}
	if err := instance.Start(); err != nil {
		return err
	}
	server.WaitForExitSignal()
	return instance.Stop()
}

// Status will determine whether or not the daemon process is running. If it is,
// it returns the non-nil os.Process of that daemon.
func Status() (*os.Process, error) {
	cntxt := daemonContext()
	proc, err := cntxt.Search()
	if err != nil && !isIgnorableError(err) {
		return nil, err
	}
	return proc, nil
}

// Kill force-kills the daemon if it's running, otherwise does nothing.
func Kill() error {
	proc, err := daemonContext().Search()
	if err != nil && !isIgnorableError(err) {
		return err
	}
	if proc != nil {
		return proc.Kill()
	}
	return nil
}

// If the pidfile for the daemon doesn't exist, cntxt.Search() throws a
// PathError. In that case, we assume the daemon is not running, and return nil.
func isIgnorableError(err error) bool {
	var pathError *os.PathError
	if errors.As(err, &pathError) {
		return true
	}
	if err.Error() == "EOF" {
		return true
	}
	return false
}

// daemonContext returns a consistent go-daemon context that is used to control
// the daemon process.
func daemonContext() *godaemon.Context {
	logFile, _ := xdg.StateFile("xlocal/daemon.log")
	pidFile, _ := xdg.StateFile("xlocal/daemon.pid")
	return &godaemon.Context{
		LogFileName: logFile,
		LogFilePerm: 0o644,
		PidFileName: pidFile,
		PidFilePerm: 0o644,
		Umask:       0o27,
	}
}
