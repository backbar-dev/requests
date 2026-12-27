package main

import (
	"context"
	"errors"

	"github.com/backbar-dev/requests/internal/config"
	"github.com/backbar-dev/requests/internal/store"
)

func prepareDemoData(publicURL, path string) error {
	if publicURL != config.DemoURL {
		return errors.New("-demo-data requires PUBLIC_URL=" + config.DemoURL)
	}
	return store.PrepareDemoData(context.Background(), path)
}

func openDatabase(ctx context.Context, cfg config.Config) (*store.Store, error) {
	if cfg.PublicURL == config.DemoURL {
		err := store.PrepareDemoData(ctx, cfg.SQLitePath)
		if err != nil && !errors.Is(err, store.ErrDemoExists) {
			return nil, err
		}
	}
	// The ordinary startup checks, including ForDemo's generation check
	// before serving, still apply to every existing database.
	return store.Open(ctx, cfg.SQLitePath)
}
