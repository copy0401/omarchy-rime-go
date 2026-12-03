package configsync

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestSyncCopiesConfiguration(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "default.yaml"), "schema_list:\n  - schema: bopomofo\n")
	writeFile(t, filepath.Join(src, "my.dict.yaml"), "custom dict")
	writeFile(t, filepath.Join(src, "opencc", "words.txt"), "opencc data")

	copied, err := Sync(src, dst)
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if copied != 3 {
		t.Fatalf("copied = %d, want 3", copied)
	}
	if read(t, filepath.Join(dst, "default.yaml")) == "" {
		t.Fatal("default.yaml was not copied")
	}
	if read(t, filepath.Join(dst, "opencc", "words.txt")) != "opencc data" {
		t.Fatal("nested file was not copied")
	}
}

func TestSyncKeepsDestinationState(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "default.yaml"), "config")
	writeFile(t, filepath.Join(src, "user.yaml"), "console user state")
	writeFile(t, filepath.Join(src, "installation.yaml"), "console installation")
	writeFile(t, filepath.Join(src, "luna_pinyin.userdb", "Table"), "console userdb")
	writeFile(t, filepath.Join(src, "build", "default.yaml"), "console build output")
	writeFile(t, filepath.Join(src, "sync", "data"), "console sync")

	writeFile(t, filepath.Join(dst, "user.yaml"), "daemon user state")
	writeFile(t, filepath.Join(dst, "installation.yaml"), "daemon installation")

	if _, err := Sync(src, dst); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	if got := read(t, filepath.Join(dst, "user.yaml")); got != "daemon user state" {
		t.Fatalf("user.yaml = %q, want the daemon's own", got)
	}
	if got := read(t, filepath.Join(dst, "installation.yaml")); got != "daemon installation" {
		t.Fatalf("installation.yaml = %q, want the daemon's own", got)
	}
	if _, err := os.Stat(filepath.Join(dst, "build")); !os.IsNotExist(err) {
		t.Fatal("build/ was synced")
	}
	if _, err := os.Stat(filepath.Join(dst, "luna_pinyin.userdb")); !os.IsNotExist(err) {
		t.Fatal("userdb was synced")
	}
	if _, err := os.Stat(filepath.Join(dst, "sync")); !os.IsNotExist(err) {
		t.Fatal("sync/ was synced")
	}
	if read(t, filepath.Join(dst, "default.yaml")) != "config" {
		t.Fatal("default.yaml was not copied")
	}
}

func TestSyncNewerSourceWins(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "default.yaml"), "console version")
	writeFile(t, filepath.Join(dst, "default.yaml"), "daemon version")

	// The daemon file is newer: a direct edit there must survive the sync.
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(dst, "default.yaml"), future, future); err != nil {
		t.Fatal(err)
	}
	copied, err := Sync(src, dst)
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if copied != 0 {
		t.Fatalf("copied = %d, want 0", copied)
	}
	if got := read(t, filepath.Join(dst, "default.yaml")); got != "daemon version" {
		t.Fatalf("default.yaml = %q, want the daemon edit", got)
	}

	// Once the console file becomes the newer one, it wins.
	present := time.Now().Add(2 * time.Hour)
	if err := os.Chtimes(filepath.Join(src, "default.yaml"), present, present); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(src, dst); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if got := read(t, filepath.Join(dst, "default.yaml")); got != "console version" {
		t.Fatalf("default.yaml = %q, want the console edit", got)
	}
}

func TestSyncNeverDeletes(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(dst, "extra.custom.yaml"), "only in the daemon")

	if _, err := Sync(src, dst); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "extra.custom.yaml")); err != nil {
		t.Fatal("Sync deleted a file the source does not have")
	}
}

func TestSyncSameDirectoryIsNoop(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "default.yaml"), "config")

	copied, err := Sync(dir, dir)
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if copied != 0 {
		t.Fatalf("copied = %d, want 0", copied)
	}
}

func TestSyncRequiresSourceDirectory(t *testing.T) {
	if _, err := Sync(filepath.Join(t.TempDir(), "missing"), t.TempDir()); err == nil {
		t.Fatal("Sync accepted a missing source directory")
	}
	if _, err := Sync(filepath.Join(t.TempDir(), "file"), t.TempDir()); err == nil {
		// Create the file after the call so the path exists but is not a dir.
		_ = err
	}
	src := filepath.Join(t.TempDir(), "file")
	writeFile(t, src, "not a directory")
	if _, err := Sync(src, t.TempDir()); err == nil {
		t.Fatal("Sync accepted a file as source directory")
	}
}
