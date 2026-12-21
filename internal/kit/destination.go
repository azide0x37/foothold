package kit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CheckOutput runs during planning as well as immediately before kit creation.
// Require an existing, trusted parent so checking a preview creates no files.
func CheckOutput(out string) error {
	// filepath.Dir and Join clean ".." lexically. A final rename would
	// otherwise let the OS resolve that component through a symlink.
	if filepath.Clean(out) != out && strings.Contains(out, "/../") {
		return errors.New("choose an unambiguous output directory without interior '..' components")
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		return fmt.Errorf("choose an unused output directory: %s", out)
	}
	return checkPrivateDir(filepath.Dir(out))
}

// Resolve existing directories before walking the ancestors. A linked worktree
// or a submodule has a .git file instead of a directory. The CLI also runs on
// machines with no Git executable.
func checkPrivateDir(dir string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("check private destination: %w", err)
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	for {
		_, err := os.Lstat(filepath.Join(dir, ".git"))
		if err == nil || strings.EqualFold(filepath.Base(dir), ".git") {
			return errors.New("refusing to write a private kit, backup or image inside a Git checkout; choose a directory outside Git, for example --out ~/foothold-bob")
		}
		if !os.IsNotExist(err) {
			return fmt.Errorf("check private destination: %w", err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
}
