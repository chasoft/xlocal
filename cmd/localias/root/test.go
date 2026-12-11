package root

import (
	"fmt"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"

	"github.com/peterldowns/localias/cmd/localias/shared"
	"github.com/peterldowns/localias/pkg/config"
	"github.com/peterldowns/localias/pkg/doctor"
	"github.com/peterldowns/localias/pkg/domain"
	"github.com/peterldowns/localias/pkg/sys"
)

var testCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "test [alias]",
	Aliases: []string{"probe", "ping"},
	Short:   "verify DNS, /etc/hosts, upstream port, TLS, and HTTP response for aliases",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		cfg, err := shared.LoadConfig()
		if err != nil {
			return err
		}
		synced := doctor.SyncedHostsMap(shared.Controller())

		var targets []config.Entry
		if len(args) == 1 {
			wantHost := domain.Host(args[0])
			found := false
			for _, e := range cfg.Entries {
				if e.Alias == args[0] || domain.Host(e.Alias) == wantHost {
					targets = append(targets, e)
					found = true
					break
				}
			}
			if !found {
				targets = append(targets, config.Entry{Alias: args[0]})
			}
		} else {
			if len(cfg.Entries) == 0 {
				fmt.Println("no aliases configured yet")
				return nil
			}
			targets = cfg.Entries
		}

		green := color.New(color.FgGreen).SprintFunc()
		yellow := color.New(color.FgYellow).SprintFunc()
		red := color.New(color.FgRed).SprintFunc()
		blue := color.New(color.FgCyan, color.Bold).SprintFunc()

		failures := 0
		for _, entry := range targets {
			url := domain.DisplayURL(entry.Alias)
			host := domain.Host(entry.Alias)
			fmt.Printf("%s  (%s)\n", blue(url), entry.TargetDisplay())

			if synced[host] {
				fmt.Printf("  %s /etc/hosts synced\n", green("✓"))
			} else {
				fmt.Printf("  %s /etc/hosts missing entry (run `localias reload`)\n", red("✗"))
			}

			for _, p := range entry.Ports() {
				if sys.IsPortOpen(p, 250*time.Millisecond) {
					fmt.Printf("  %s upstream port %d listening\n", green("✓"), p)
				} else {
					fmt.Printf("  %s upstream port %d not listening (start your dev server)\n", yellow("!"), p)
				}
			}

			probe := sys.ProbeAlias(entry.Alias, cfg.CaddyStatePath(), 3*time.Second)
			if probe.DNSResolved {
				fmt.Printf("  %s DNS resolved -> %s\n", green("✓"), strings.Join(probe.ResolvedIPs, ", "))
			} else {
				fmt.Printf("  %s DNS failed: %s\n", red("✗"), probe.Error)
				failures++
				continue
			}

			if probe.Reachable {
				tlsInfo := "HTTP"
				if probe.TLSChecked && probe.TLSTrusted {
					tlsInfo = "TLS trusted"
				}
				fmt.Printf("  %s %s · HTTP %d (%dms)\n", green("✓"), tlsInfo, probe.HTTPStatus, probe.Latency.Milliseconds())
			} else {
				fmt.Printf("  %s Request failed: %s\n", red("✗"), probe.Error)
				failures++
			}
		}

		if failures > 0 {
			return fmt.Errorf("%d alias test(s) failed", failures)
		}
		return nil
	},
}

func init() {
	Command.AddCommand(testCmd)
}
