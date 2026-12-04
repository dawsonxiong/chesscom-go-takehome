// Package migrations embeds the SQL schema so the server binary is self-contained.
package migrations

import "embed"

// FS holds the ordered *.sql migration files.
//
//go:embed *.sql
var FS embed.FS
