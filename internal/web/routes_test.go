//go:build !dev

package web

import (
	"path/filepath"
	"testing"

	"github.com/backbar-dev/circuit/backbar"
	"github.com/backbar-dev/requests/internal/config"
)

// A development build adds /elements. Check only the production table.
func TestDeclaredRoutes(t *testing.T) {
	file, err := backbar.LoadDir(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Deps{Config: config.Config{PublicURL: origin}, Site: nativeSite})
	if err != nil {
		t.Fatal(err)
	}
	if err := backbar.CheckRouter(srv.Routes(), file); err != nil {
		t.Fatal(err)
	}
}
