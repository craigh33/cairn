// Package migrations embeds the ordered database schema.
package migrations

import "embed"

// Scripts contains the shared SQLite and PostgreSQL migrations.
//
//go:embed *.sql
var Scripts embed.FS
