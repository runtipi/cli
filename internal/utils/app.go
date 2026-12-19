package utils

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/runtipi/cli/internal/config"
)

type AppBackup struct {
	Name      string
	Size      string
	CreatedAt string
}

func validBackupComponent(value string) bool {
	return filepath.IsLocal(value) && value != "." && !strings.ContainsAny(value, "/:\\")
}

func GetAppBackups(urn string) ([]AppBackup, error) {
	app, store, ok := strings.Cut(urn, ":")
	if !ok || !validBackupComponent(app) || !validBackupComponent(store) {
		return nil, errors.New("invalid app URN")
	}

	files, err := os.ReadDir(filepath.Join(config.RootFolder, "backups", store, app))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var backups []AppBackup
	for _, file := range files {
		name := file.Name()
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".tar.gz") {
			continue
		}
		info, err := file.Info()
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}

		backups = append(backups, AppBackup{
			Name:      name,
			Size:      fmt.Sprintf("%.2f MB", float64(info.Size())/1024/1024),
			CreatedAt: info.ModTime().In(time.Local).String(),
		})
	}
	return backups, nil
}
