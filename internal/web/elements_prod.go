//go:build !dev

package web

import "github.com/backbar-dev/circuit/router"

// devRoutes adds nothing outside a development build; see elements_dev.go.
func (s *Server) devRoutes(*router.Router) {}
