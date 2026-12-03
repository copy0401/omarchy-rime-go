// Package configsync copies Rime configuration files from the console's user
// directory into the daemon's.
//
// The console and the daemon keep separate librime user directories (two
// processes cannot share a Rime userdb), but they must not have two separate
// configurations: the user edits default.yaml and customisation files in the
// console directory and expects the 重新部署 button to apply them to the
// running input method.  The daemon therefore syncs the console's
// configuration into its own directory before it re-runs the deployment.
//
// Only configuration is synced.  The per-directory state stays where it is:
// the user dictionaries (*.userdb), user.yaml, installation.yaml, the sync/
// directory and the deployed build/ output.
package configsync

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// stateNames are files (relative paths) that belong to the receiving
// directory and are never overwritten by a sync.
var stateNames = map[string]bool{
	"installation.yaml": true,
	"user.yaml":         true,
}

// isStateDir reports whether a directory inside the user directory holds
// per-directory state instead of configuration.
func isStateDir(name string) bool {
	return name == "build" || name == "sync" || strings.HasSuffix(name, ".userdb")
}

// Sync copies the configuration files of src into dst.  A file is copied when
// the destination does not have it or when the source is newer, so a file the
// user edited directly in the daemon directory wins over an older console
// copy.  Nothing is ever deleted: removing a configuration file in one
// directory does not silently revert the other one.  It returns the number of
// files copied.
func Sync(src, dst string) (int, error) {
	info, err := os.Stat(src)
	if err != nil {
		return 0, fmt.Errorf("source directory: %w", err)
	}
	if !info.IsDir() {
		return 0, fmt.Errorf("source %s is not a directory", src)
	}
	if err := os.MkdirAll(dst, 0755); err != nil {
		return 0, fmt.Errorf("destination directory: %w", err)
	}

	srcRoot, err := filepath.Abs(src)
	if err != nil {
		return 0, err
	}
	dstRoot, err := filepath.Abs(dst)
	if err != nil {
		return 0, err
	}
	if srcRoot == dstRoot {
		return 0, nil
	}

	return syncTree(srcRoot, dstRoot, srcRoot)
}

func syncTree(root, dst, dir string) (int, error) {
	copied := 0
	entries, err := os.ReadDir(dir)
	if err != nil {
		return copied, fmt.Errorf("read %s: %w", dir, err)
	}

	for _, entry := range entries {
		name := entry.Name()
		source := filepath.Join(dir, name)
		relative, err := filepath.Rel(root, source)
		if err != nil {
			return copied, err
		}

		if entry.IsDir() {
			if isStateDir(name) {
				continue
			}
			n, err := syncTree(root, dst, source)
			if err != nil {
				return copied, err
			}
			copied += n
			continue
		}
		if !entry.Type().IsRegular() || stateNames[name] {
			continue
		}

		destination := filepath.Join(dst, relative)
		if newer, err := needsCopy(source, destination); err != nil {
			return copied, err
		} else if !newer {
			continue
		}

		if err := copyFile(source, destination); err != nil {
			return copied, err
		}
		copied++
	}
	return copied, nil
}

// needsCopy reports whether the source file should replace the destination.
func needsCopy(src, dst string) (bool, error) {
	dstInfo, err := os.Stat(dst)
	if err != nil {
		if os.IsNotExist(err) {
			return true, nil
		}
		return false, err
	}
	srcInfo, err := os.Stat(src)
	if err != nil {
		return false, err
	}
	return srcInfo.ModTime().After(dstInfo.ModTime()), nil
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}

	source, err := os.Open(src)
	if err != nil {
		return err
	}
	defer source.Close()

	// Write to a temporary file and rename it, so the daemon never sees a
	// half-written configuration file when the console is killed mid-copy.
	temp, err := os.CreateTemp(filepath.Dir(dst), ".omarchy-rime-sync-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()

	if _, err := io.Copy(temp, source); err != nil {
		temp.Close()
		os.Remove(tempName)
		return err
	}
	if err := temp.Close(); err != nil {
		os.Remove(tempName)
		return err
	}

	srcInfo, err := os.Stat(src)
	if err != nil {
		os.Remove(tempName)
		return err
	}
	if err := os.Chtimes(tempName, srcInfo.ModTime(), srcInfo.ModTime()); err != nil {
		os.Remove(tempName)
		return err
	}
	if err := os.Rename(tempName, dst); err != nil {
		os.Remove(tempName)
		return err
	}
	return nil
}

// Walk exists for tests: it lists the configuration files below a directory,
// the same set Sync would consider.
func Walk(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && isStateDir(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if stateNames[entry.Name()] {
			return nil
		}
		files = append(files, relative)
		return nil
	})
	return files, err
}
