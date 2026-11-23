
package database

import (
    "database/sql"
    "fmt"
	"time"
	"context"


    _ "github.com/jackc/pgx/v5/stdlib"
)

func Connect(ctx context.Context) (*sql.DB, error) {
   dsn := "postgres://postgres:postgres123@127.0.0.1:5432/urlshortener?sslmode=disable"
    db, err := sql.Open("pgx", dsn)
    if err != nil {
        return nil, fmt.Errorf("opening database: %w", err)
    }
	db.SetMaxOpenConns(25)
    db.SetMaxIdleConns(10)
    db.SetConnMaxLifetime(30 * time.Minute)
    db.SetConnMaxIdleTime(5 * time.Minute)

    if err := db.PingContext(ctx); err != nil {
        db.Close()
        return nil, fmt.Errorf("pinging database: %w", err)
    }

    return db, nil
}
