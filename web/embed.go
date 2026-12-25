package web

import "embed"

//go:embed index.html style.css app.js setup.html logo.png icon.ico
var Assets embed.FS

//go:embed icon.ico
var IconICO []byte
