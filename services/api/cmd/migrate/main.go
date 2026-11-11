// Command migrate applies the embedded SQL migrations exactly as the API does
// at startup (golang-migrate up, then the application grant sync), and prints
// the resulting schema version. deploy/vps/rehearse-migrations.sh uses it to
// rehearse an upgrade against a restored dump.
//
//	SYNTROPY_DATABASE_MIGRATE_URL=postgres://... go run ./cmd/migrate
package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/lib/pq"

	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/migrations"
)

func main() {
	url := os.Getenv("SYNTROPY_DATABASE_MIGRATE_URL")
	if url == "" {
		fmt.Fprintln(os.Stderr, "SYNTROPY_DATABASE_MIGRATE_URL is required")
		os.Exit(2)
	}
	if err := db.RunMigrations(url, migrations.FS, "."); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
	conn, err := sql.Open("postgres", url)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open:", err)
		os.Exit(1)
	}
	defer conn.Close()
	var version int
	var dirty bool
	if err := conn.QueryRow(`SELECT version, dirty FROM schema_migrations`).Scan(&version, &dirty); err != nil {
		fmt.Fprintln(os.Stderr, "read version:", err)
		os.Exit(1)
	}
	fmt.Printf("schema version %d dirty=%v\n", version, dirty)
	if dirty {
		os.Exit(1)
	}
}
