package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/flaggx/landfall/internal/bootstrap"
	"github.com/flaggx/landfall/internal/config"
	"github.com/flaggx/landfall/internal/deploy"
	"github.com/spf13/cobra"
)

// Version is set at build time via -ldflags (see Makefile / GoReleaser).
// When unset (e.g. `go install`), it falls back to module build info.
var Version = "dev"

func init() {
	if Version != "dev" {
		return
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			Version = v
		}
	}
}

var (
	projectDir string
	envName    string
	deployRef  string

	deployBuild             string
	deployAllowNodeMismatch bool
	followLogs              bool
	withCaddy               bool
)

func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:     "landfall",
		Short:   "Make landfall on your VPS — deploy Git apps without big-cloud lock-in",
		Version: Version,
		Long: `Landfall deploys Git apps to your own Ubuntu VPS: build on the server, systemd,
secrets, optional Postgres/Redis/Caddy, backups, and a path to scale out.

Config: landfall.toml (or legacy vpsdeploy.toml) in your app repo.
Secrets: ~/.config/landfall/ (or legacy ~/.config/vpsdeploy/).

Supported core path: init → security harden → bootstrap → optional db/redis
bootstrap → secrets → deploy → check. See README for experimental commands.`,
	}

	root.SetVersionTemplate("landfall {{.Version}}\n")
	root.PersistentFlags().StringVar(&projectDir, "project-dir", ".", "Directory containing landfall.toml (or vpsdeploy.toml)")

	root.AddCommand(newVersionCmd())
	root.AddCommand(newInitCmd())
	root.AddCommand(newBootstrapCmd())
	root.AddCommand(newDeployCmd())
	root.AddCommand(newStatusCmd())
	root.AddCommand(newLogsCmd())
	root.AddCommand(newSecretsCmd())
	root.AddCommand(newDBCmd())
	root.AddCommand(newRedisCmd())
	root.AddCommand(newSecurityCmd())
	root.AddCommand(newCheckCmd())

	return root
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print landfall version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "landfall %s\n", Version)
		},
	}
}

func newInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Create a landfall.toml in the current project",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInit()
		},
	}
}

func newBootstrapCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "bootstrap",
		Short: "One-time VPS setup for an environment",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfigForConnection()
			if err != nil {
				return err
			}
			return bootstrap.Run(cfg, withCaddy)
		},
	}
	cmd.Flags().StringVar(&envName, "env", "prod", "Environment name from landfall.toml")
	cmd.Flags().BoolVar(&withCaddy, "caddy", false, "Install and configure Caddy reverse proxy")
	return cmd
}

func newDeployCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "deploy",
		Short: "Deploy the latest code to an environment",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			_, err = deploy.Run(cfg, deploy.Options{
				Ref:               deployRef,
				Build:             deployBuild,
				AllowNodeMismatch: deployAllowNodeMismatch,
			})
			return err
		},
	}
	cmd.Flags().StringVar(&envName, "env", "prod", "Environment name from landfall.toml")
	cmd.Flags().StringVar(&deployRef, "ref", "", "Git ref to deploy (branch, tag, or commit). Defaults to configured branch.")
	cmd.Flags().StringVar(&deployBuild, "build", "", "Where to build: \"remote\" (on the VPS) or \"local\" (on this machine, then upload). Defaults to the environment's build setting, then remote.")
	cmd.Flags().BoolVar(&deployAllowNodeMismatch, "allow-node-mismatch", false, "Let a local build proceed when this machine and the server run different Node.js major versions")
	return cmd
}

func newStatusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show deployment status for an environment",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfigForConnection()
			if err != nil {
				return err
			}
			return deploy.Status(cfg)
		},
	}
	cmd.Flags().StringVar(&envName, "env", "prod", "Environment name from landfall.toml")
	return cmd
}

func newLogsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Show systemd logs for an environment",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfigForConnection()
			if err != nil {
				return err
			}
			return deploy.Logs(cfg, followLogs)
		},
	}
	cmd.Flags().StringVar(&envName, "env", "prod", "Environment name from landfall.toml")
	cmd.Flags().BoolVarP(&followLogs, "follow", "f", false, "Follow log output")
	return cmd
}

func loadConfig() (*config.ResolvedConfig, error) {
	return config.LoadResolved(envName, projectDir)
}

// loadConfigForConnection loads project config without requiring secrets.
// Use for harden/bootstrap/db/redis/status/logs — those run before secrets exist —
// and for check, which reports missing secrets itself.
func loadConfigForConnection() (*config.ResolvedConfig, error) {
	return config.LoadWithOptions(envName, projectDir, config.LoadOptions{ResolveSecrets: false})
}

func runInit() error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}

	for _, name := range []string{config.ProjectConfigName, config.LegacyProjectConfigName} {
		path := filepath.Join(absDir, name)
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("%s already exists", path)
		}
	}
	target := filepath.Join(absDir, config.ProjectConfigName)

	reader := bufio.NewReader(os.Stdin)

	name := prompt(reader, "Project name", filepath.Base(absDir))
	repo := prompt(reader, "Git repo (SSH URL)", "git@github.com:you/your-repo.git")
	host := prompt(reader, "VPS host (IP or domain)", "")
	user := prompt(reader, "SSH user", "deploy")

	prodPath := prompt(reader, "Prod deploy path", fmt.Sprintf("/var/www/%s-prod", name))
	prodBranch := prompt(reader, "Prod branch", "main")
	prodPort := promptInt(reader, "Prod port", 3000)
	prodDomain := prompt(reader, "Prod domain (optional, for Caddy)", "")

	devPath := prompt(reader, "Dev deploy path", fmt.Sprintf("/var/www/%s-dev", name))
	devBranch := prompt(reader, "Dev branch", "develop")
	devPort := promptInt(reader, "Dev port", 3001)
	devDomain := prompt(reader, "Dev domain (optional)", "")

	cfg := config.ProjectConfig{
		Project: config.Project{
			Name: name,
			Repo: repo,
		},
		Environments: map[string]config.Environment{
			"prod": {
				Host:        host,
				User:        user,
				Path:        prodPath,
				Branch:      prodBranch,
				Port:        prodPort,
				Domain:      prodDomain,
				HealthCheck: fmt.Sprintf("http://127.0.0.1:%d/api/health", prodPort),
				Env: map[string]string{
					"NODE_ENV":     "production",
					"DATABASE_URL": "{{secret:prod_db_url}}",
					"REDIS_URL":    "{{secret:prod_redis_url}}",
				},
			},
			"dev": {
				Host:        host,
				User:        user,
				Path:        devPath,
				Branch:      devBranch,
				Port:        devPort,
				Domain:      devDomain,
				HealthCheck: fmt.Sprintf("http://127.0.0.1:%d/api/health", devPort),
				Env: map[string]string{
					// Not NODE_ENV=development: that would build and run the
					// app in Next.js's development mode (see nodeEnvWarning).
					"APP_ENV":      "development",
					"DATABASE_URL": "{{secret:dev_db_url}}",
					"REDIS_URL":    "{{secret:dev_redis_url}}",
				},
			},
		},
	}

	if err := config.WriteProjectConfig(target, cfg); err != nil {
		return err
	}

	globalDir, err := config.EnsureGlobalConfigDir()
	if err != nil {
		return err
	}

	fmt.Fprintf(os.Stdout, "Created %s\n", target)
	fmt.Fprintf(os.Stdout, "Global config directory: %s\n", globalDir)
	fmt.Fprintln(os.Stdout, "Optional: run `landfall secrets init` to set up local secrets")
	return nil
}

func prompt(reader *bufio.Reader, label, defaultValue string) string {
	if defaultValue != "" {
		fmt.Fprintf(os.Stdout, "%s [%s]: ", label, defaultValue)
	} else {
		fmt.Fprintf(os.Stdout, "%s: ", label)
	}

	line, _ := reader.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return defaultValue
	}
	return line
}

func promptInt(reader *bufio.Reader, label string, defaultValue int) int {
	raw := prompt(reader, label, strconv.Itoa(defaultValue))
	value, err := strconv.Atoi(raw)
	if err != nil {
		return defaultValue
	}
	return value
}
