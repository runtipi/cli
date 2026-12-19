package commands_test

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/runtipi/cli/internal/commands"
	"github.com/runtipi/cli/internal/config"
	"github.com/runtipi/cli/internal/types"
)

func TestAppCommandsFollowAPIResults(t *testing.T) {
	old := config.RootFolder
	config.RootFolder = t.TempDir()
	t.Cleanup(func() { config.RootFolder = old })
	t.Setenv("PATH", config.RootFolder)
	if err := os.WriteFile(filepath.Join(config.RootFolder, "docker"), []byte("#!/bin/sh\nprintf '%064d' 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		command          types.AppCommand
		path, status, id string
		wantError        bool
	}{
		{types.AppCommandStart, "/operations/id", "succeeded", "id", false},
		{types.AppCommandStop, "/operations/id", "failed", "id", true},
		{types.AppCommandReset, "/operations/id", "succeeded", "other", true},
		{types.AppCommandRestore, "/operations/id", "succeeded", "id", false},
		{types.AppCommandUninstall, "/operations/id", "succeeded", "id", false},
		{types.AppCommandBackup, "/job?requestId=id", "succeeded", "id", false},
		{types.AppCommandUpdate, "/job?requestId=id", "cancelled", "id", true},
	} {
		t.Run(string(tc.command), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" {
					fmt.Fprint(w, `{"requestId":"id"}`)
					return
				}
				if r.URL.RequestURI() != "/api/app-lifecycle/demo:store"+tc.path {
					t.Errorf("unexpected URL %s", r.URL)
				}
				fmt.Fprintf(w, `{"job":{"requestId":%q,"status":%q}}`, tc.id, tc.status)
			}))
			defer server.Close()
			env := fmt.Sprintf("INTERNAL_IP=127.0.0.1\nNGINX_PORT=%d\n", server.Listener.Addr().(*net.TCPAddr).Port)
			if err := os.WriteFile(filepath.Join(config.RootFolder, ".env"), []byte(env), 0600); err != nil {
				t.Fatal(err)
			}
			err := commands.RunApp(types.AppArgs{Command: tc.command, ID: "demo:store", BackupFilename: "demo.tar.gz"})
			if (err != nil) != tc.wantError {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}
