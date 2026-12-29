package main

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

//go:embed migrations/*.sql
var scripts embed.FS
var versionName = regexp.MustCompile(`^([0-9]{4})_[a-z0-9_]+\.sql$`)

type migration struct{ name, body, checksum string }

func plan(files []migration, applied []migration) ([]migration, error) {
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	for i, f := range files {
		if !versionName.MatchString(f.name) || i > 0 && f.name[:4] == files[i-1].name[:4] || strings.TrimSpace(f.body) == "" {
			return nil, fmt.Errorf("invalid or duplicate migration %q", f.name)
		}
		if i < len(applied) && (f.name != applied[i].name || f.checksum != applied[i].checksum) {
			return nil, fmt.Errorf("migration history differs at %s, restore original scripts and append a new version", applied[i].name)
		}
	}
	if len(applied) > len(files) {
		return nil, fmt.Errorf("database is newer than server")
	}
	return files[len(applied):], nil
}
func migrate(db *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// GET_LOCK is bound to a MySQL session. Keep the same connection through all scripts.
	var locked int
	const key = "CONCAT('lanchat:',LEFT(SHA2(DATABASE(),256),48))"
	if err = conn.QueryRowContext(ctx, "SELECT GET_LOCK("+key+", 30)").Scan(&locked); err != nil {
		return err
	}
	if locked != 1 {
		return fmt.Errorf("migration lock unavailable")
	}
	defer conn.ExecContext(context.Background(), "SELECT RELEASE_LOCK("+key+")")
	_, err = conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS lanchat_migrations(
 name VARCHAR(180) PRIMARY KEY, checksum CHAR(64) NOT NULL,
 started_at DATETIME NOT NULL, applied_at DATETIME NULL
 ) ENGINE=InnoDB`)
	if err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT name,checksum,applied_at IS NOT NULL FROM lanchat_migrations ORDER BY name")
	if err != nil {
		return err
	}
	defer rows.Close()
	var applied, files []migration
	for rows.Next() {
		var m migration
		var ok bool
		if err = rows.Scan(&m.name, &m.checksum, &ok); err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("incomplete migration %s; inspect schema and repair before restart", m.name)
		}
		applied = append(applied, m)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	entries, err := scripts.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, e := range entries {
		b, err := scripts.ReadFile("migrations/" + e.Name())
		if err != nil {
			return err
		}
		files = append(files, migration{e.Name(), string(b), fmt.Sprintf("%x", digest(string(b)))})
	}
	todo, err := plan(files, applied)
	if err != nil {
		return err
	}
	for _, f := range todo {
		log.Println("applying", f.name)
		_, err = conn.ExecContext(ctx, "INSERT INTO lanchat_migrations(name,checksum,started_at) VALUES(?,?,UTC_TIMESTAMP())", f.name, f.checksum)
		if err != nil {
			return err
		}
		if _, err = conn.ExecContext(ctx, f.body); err != nil {
			return fmt.Errorf("applying %s: %w", f.name, err)
		}
		_, err = conn.ExecContext(ctx, "UPDATE lanchat_migrations SET applied_at=UTC_TIMESTAMP() WHERE name=?", f.name)
		if err != nil {
			return err
		}
	}
	log.Printf("migrations applied=%d new=%d", len(applied), len(todo))
	return nil
}
func initSchema(cfg *mysql.Config) error {
	m := cfg.Clone()
	m.MultiStatements = true
	m.ReadTimeout = 31 * time.Minute
	connector, err := mysql.NewConnector(m)
	if err != nil {
		return err
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	return migrate(db)
}
