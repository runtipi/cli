package utils_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/runtipi/cli/internal/config"
	"github.com/runtipi/cli/internal/utils"
)

func TestAppBackups(t *testing.T) {
	old := config.RootFolder
	config.RootFolder = t.TempDir()
	t.Cleanup(func() { config.RootFolder = old })
	const urn = "my-app:my-store"
	if list, err := utils.GetAppBackups(urn); err != nil || len(list) != 0 {
		t.Fatalf("missing directory: %v %v", list, err)
	}
	dir := filepath.Join(config.RootFolder, "backups", "my-store", "my-app")
	if err := os.MkdirAll(filepath.Join(dir, "directory.tar.gz"), 0755); err != nil {
		t.Fatal(err)
	}
	const archive = "my-app-my-store-1793651579752.tar.gz"
	stamp := time.Unix(1793651579, 0)
	for _, name := range []string{archive, "uploaded.tar.gz", ".hidden.tar.gz", "partial.tar.gz.tmp"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, make([]byte, 1024*1024), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(archive, filepath.Join(dir, "link.tar.gz")); err != nil {
		t.Fatal(err)
	}
	list, err := utils.GetAppBackups(urn)
	if err != nil || len(list) != 2 || list[0].Name != archive || list[1].Name != "uploaded.tar.gz" || list[0].Size != "1.00 MB" || list[0].CreatedAt != stamp.String() {
		t.Fatalf("unexpected archives: %+v %v", list, err)
	}
	for _, bad := range []string{"app", ":store", "app:..", "app:foo/bar", "a:b:c"} {
		if _, err := utils.GetAppBackups(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
