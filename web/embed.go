package web

import "embed"

// Assets contains the local browser application. No CDN or external web assets are used.
//
//go:embed static/*
var Assets embed.FS
