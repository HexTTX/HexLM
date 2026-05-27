package main

import (
	"embed"
	"io/fs"

	"hexmlm/internal/bootstrap"
)

//go:embed frontend/dist/*
var embeddedFrontend embed.FS

func registerEmbeddedFrontendFS() {
	frontendFS, err := fs.Sub(embeddedFrontend, "frontend/dist")
	if err != nil {
		return
	}
	bootstrap.SetEmbeddedFrontendFS(frontendFS)
}
