package web

import "embed"

//go:embed templates/*.html templates/admin/*.html templates/auth/*.html templates/customer/*.html static/* static/js/* static/css/* static/images/* static/images/games/* static/images/payments/*
var FS embed.FS
