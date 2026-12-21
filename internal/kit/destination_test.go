package kit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azide0x37/foothold/internal/config"
)

func TestPrivateDestinations(t *testing.T) {
	for _, kind := range []string{"checkout", "worktree"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			repo := filepath.Join(root, "project")
			sub := filepath.Join(repo, "nested")
			if err := os.MkdirAll(sub, 0700); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(repo, ".git")
			if kind == "checkout" {
				if err := os.Mkdir(marker, 0700); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(marker, []byte("gitdir: elsewhere"), 0600); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(root, "link")
			if err := os.Symlink(sub, link); err != nil {
				t.Fatal(err)
			}
			if err := CheckOutput(link + "/../bob"); err == nil {
				t.Fatal("accepted ambiguous symlink and parent traversal")
			}
			if err := CheckBoot(sub); err == nil || !strings.Contains(err.Error(), "Git checkout") {
				t.Fatalf("accepted boot destination in Git: %v", err)
			}
			for _, dir := range []string{repo, sub, link} {
				out := filepath.Join(dir, "bob")
				for _, err := range []error{
					CheckOutput(out),
					Write(out, "missing", config.Setup{}, config.Tunnel{}),
					Install(dir, "unused"),
				} {
					if err == nil || !strings.Contains(err.Error(), "Git checkout") {
						t.Errorf("expected refusal before writing to %s, got %v", dir, err)
					}
				}
				if _, err := os.Lstat(out); !os.IsNotExist(err) {
					t.Fatal("output created")
				}
			}
			safe := filepath.Join(root, "bob")
			if err := CheckOutput(safe); err != nil {
				t.Fatal(err)
			}
			if err := CheckOutput(filepath.Join(safe, "missing-parent")); err == nil {
				t.Fatal("accepted an unresolved destination")
			}
		})
	}
}
