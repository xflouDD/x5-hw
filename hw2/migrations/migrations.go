package migrations

import (
	"context"
	"database/sql"
	"embed"
	"errors"
)

//go:embed *.sql
var files embed.FS

func Apply(ctx context.Context, db *sql.DB, direction string) error {
	if direction != "up" && direction != "down" {
		return errors.New("migration direction must be up or down")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY)")
	if err != nil {
		return err
	}
	var applied bool
	err = tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = 1)").Scan(&applied)
	if err != nil {
		return err
	}
	if (direction == "up" && !applied) || (direction == "down" && applied) {
		script, err := files.ReadFile("001_create_orders." + direction + ".sql")
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(script)); err != nil {
			return err
		}
		if direction == "up" {
			_, err = tx.ExecContext(ctx, "INSERT INTO schema_migrations (version) VALUES (1)")
		} else {
			_, err = tx.ExecContext(ctx, "DELETE FROM schema_migrations WHERE version = 1")
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
