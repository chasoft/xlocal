package root

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/peterldowns/localias/cmd/localias/shared"
	"github.com/peterldowns/localias/pkg/config"
)

var setFlags struct { //nolint:gochecknoglobals
	Port   *int
	Alias  *string
	Routes *[]string
	Reload *bool
}

var setCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "set",
	Short:   "add or edit an alias (supports multi-service path routing and --reload)",
	Aliases: []string{"add", "upsert", "update", "edit"},
	Example: shared.Example(`
# Add secure aliases (automatically upgrade http:// requests to https://)
## alias https://secure-explicit.test to 127.0.0.1:9001
localias set https://secure-explicit.test 9001
## alias https://secure-implicit.test to 127.0.0.1:9002 and reload immediately
localias set secure-implicit.test 9002 --reload

# Add insecure aliases (only support http:// requests)
## alias http://not-secure.test to 127.0.0.1:9003
localias set http://not-secure.test 9003

# Multi-service path routing under one domain:
# Route / -> 5173 and /api/* -> 8080
localias set anh.go 5173 --route /api/*=8080 --reload
# Or add a path route onto an existing alias:
localias set anh.go/api/* 8080 --reload

# Alternative forms
localias set example.test 9001
localias set -a example.test -p 9001
localias set --alias example.test --port 9001
	`),
	RunE: setImpl,
}

func setImpl(cmd *cobra.Command, args []string) error {
	alias := *setFlags.Alias
	port := *setFlags.Port

	if port == 0 && alias == "" {
		if len(args) != 2 {
			return fmt.Errorf("invalid arguments: expected [alias] [port]")
		}
		alias = args[0]
		x, err := strconv.ParseInt(args[1], 0, 0)
		if err != nil {
			return fmt.Errorf("failed to parse port: %w", err)
		}
		port = int(x)
	}

	cfg := shared.Config()

	// Support shorthand `localias set anh.go/api/* 8080`
	baseAlias, inlinePath := splitAliasPath(alias)
	if inlinePath != "" {
		updated := cfg.SetRoute(baseAlias, inlinePath, port)
		if err := cfg.Save(); err != nil {
			return err
		}
		for _, e := range cfg.Entries {
			if e.Alias == baseAlias {
				shared.PrintUpdate(e, updated)
				break
			}
		}
		if *setFlags.Reload {
			return startImpl(cmd, nil)
		}
		return nil
	}

	entry := config.Entry{
		Alias: alias,
		Port:  port,
	}

	// Support `--route /api/*=8080` flags
	if setFlags.Routes != nil && len(*setFlags.Routes) > 0 {
		routes := []config.PathRoute{{Path: "/", Port: port}}
		for _, rawRoute := range *setFlags.Routes {
			parts := strings.SplitN(rawRoute, "=", 2)
			if len(parts) != 2 {
				return fmt.Errorf("invalid --route %q (expected format: /path/*=port)", rawRoute)
			}
			rp, err := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err != nil || rp < 1 || rp > 65535 {
				return fmt.Errorf("invalid port in --route %q", rawRoute)
			}
			routes = append(routes, config.PathRoute{
				Path: config.NormalizeRoutePath(parts[0]),
				Port: rp,
			})
		}
		entry = config.Entry{
			Alias:  alias,
			Routes: routes,
		}
	}

	updated := cfg.Set(entry)
	if err := cfg.Save(); err != nil {
		return err
	}

	shared.PrintUpdate(entry, updated)

	if *setFlags.Reload {
		return startImpl(cmd, nil)
	}
	return nil
}

// splitAliasPath splits "https://anh.go/api/*" into ("https://anh.go", "/api/*").
func splitAliasPath(raw string) (string, string) {
	prefix := ""
	rest := raw
	if idx := strings.Index(rest, "://"); idx != -1 {
		prefix = rest[:idx+3]
		rest = rest[idx+3:]
	}
	slashIdx := strings.Index(rest, "/")
	if slashIdx == -1 || slashIdx == len(rest)-1 {
		return raw, ""
	}
	return prefix + rest[:slashIdx], rest[slashIdx:]
}

func init() {
	setFlags.Alias = setCmd.Flags().StringP("alias", "a", "", "domain alias e.g. example.test")
	setFlags.Port = setCmd.Flags().IntP("port", "p", 0, "local port e.g. 9000")
	setFlags.Routes = setCmd.Flags().StringSlice("route", nil, "additional path route(s) e.g. /api/*=8080")
	setFlags.Reload = setCmd.Flags().BoolP("reload", "r", false, "sync /etc/hosts and reload the proxy immediately")
	setCmd.MarkFlagsRequiredTogether("alias", "port")
	Command.AddCommand(setCmd)
}
