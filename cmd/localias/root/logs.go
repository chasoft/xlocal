package root

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/peterldowns/localias/pkg/sys"
)

var logsFlags struct { //nolint:gochecknoglobals
	Follow *bool
	Lines  *int
}

var logsCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "logs",
	Aliases: []string{"log"},
	Short:   "show or follow the localias daemon logs",
	RunE: func(_ *cobra.Command, _ []string) error {
		out, err := sys.ReadTailLogs(*logsFlags.Lines)
		if err != nil {
			return err
		}
		fmt.Println(out)
		if !*logsFlags.Follow {
			return nil
		}
		return followDaemonLog()
	},
}

func followDaemonLog() error {
	path := sys.DaemonLogPath()
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		return err
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	buf := make([]byte, 4096)
	for {
		select {
		case <-sigCh:
			return nil
		case <-ticker.C:
			for {
				n, rErr := f.Read(buf)
				if n > 0 {
					_, _ = os.Stdout.Write(buf[:n])
				}
				if errors.Is(rErr, io.EOF) || n == 0 {
					break
				}
				if rErr != nil {
					return rErr
				}
			}
		}
	}
}

func init() {
	logsFlags.Follow = logsCmd.Flags().BoolP("follow", "f", false, "follow log output live")
	logsFlags.Lines = logsCmd.Flags().IntP("lines", "n", 50, "number of trailing log lines to print")
	Command.AddCommand(logsCmd)
}
