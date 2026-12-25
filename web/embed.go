package web

import "embed"

//go:embed index.html style.css app.js setup.html
var Assets embed.FS
