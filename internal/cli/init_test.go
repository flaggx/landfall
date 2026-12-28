package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flaggx/landfall/internal/config"
)

func TestInitRefusesExistingProjectConfig(t *testing.T) {
	for _, name := range []string{config.ProjectConfigName, config.LegacyProjectConfigName} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", t.TempDir())
			path := filepath.Join(dir, name)
			const original = "[project]\nname = \"existing\"\n"
			if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
				t.Fatal(err)
			}

			root := NewRoot()
			root.SetArgs([]string{"--project-dir", dir, "init"})
			if err := root.Execute(); err == nil || !strings.Contains(err.Error(), path+" already exists") {
				t.Fatalf("init error = %v, want existing config at %s", err, path)
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != original {
				t.Fatalf("existing config changed: data=%q err=%v", data, err)
			}
			if name == config.LegacyProjectConfigName {
				if _, err := os.Stat(filepath.Join(dir, config.ProjectConfigName)); !os.IsNotExist(err) {
					t.Fatalf("init shadowed legacy config or failed to inspect new path: %v", err)
				}
			}
		})
	}
}
