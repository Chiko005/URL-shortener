package repository

import (
	"fmt"
	"errors"
	"context"
	"database/sql"
	"time"
	"github.com/jackc/pgx/v5/pgconn"
)

var ErrShortCodeExists = errors.New("short code already exists")

type URL struct{
	ID			int64
	ShortCode   string
	OriginalURL string
	CreatedAt 	time.Time
}

type URLRepository struct{
	db *sql.DB
}

func NewURLRepository(db *sql.DB) *URLRepository {
	return &URLRepository{
		db: db,
	}
}

func (r *URLRepository) Create(
	ctx context.Context,
	shortCode string,
	originalURL string,
) (*URL, error) {
	query := `
		INSERT INTO urls (short_code, original_url)
        VALUES ($1, $2)
        RETURNING id, short_code, original_url, created_at
    `
	var url URL
	err := r.db.QueryRowContext(
        ctx,
        query,
        shortCode,
        originalURL,
    ).Scan(
        &url.ID,
        &url.ShortCode,
        &url.OriginalURL,
        &url.CreatedAt,
    )

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505"{
			return nil, ErrShortCodeExists
		}
        return nil, fmt.Errorf("creating URL: %w", err)
    }

    return &url, nil
}

func (r *URLRepository) GetByShortCode(
    ctx context.Context,
    shortCode string,
) (*URL, error) {

    query := `
        SELECT id, short_code, original_url, created_at
        FROM urls
        WHERE short_code = $1
    `

    var url URL

    err := r.db.QueryRowContext(
        ctx,
        query,
        shortCode,
    ).Scan(
        &url.ID,
        &url.ShortCode,
        &url.OriginalURL,
        &url.CreatedAt,
    )

    if errors.Is(err, sql.ErrNoRows) {
        return nil, nil
    }

    if err != nil {
        return nil, fmt.Errorf("getting URL: %w", err)
    }

    return &url, nil
}


func (r *URLRepository) Update(
    ctx context.Context,
    shortCode string,
    newOriginalURL string,
) (bool, error) {

    query := `
        UPDATE urls
        SET original_url = $1
        WHERE short_code = $2
    `

    result, err := r.db.ExecContext(
        ctx,
        query,
        newOriginalURL,
        shortCode,
    )

    if err != nil {
        return false, fmt.Errorf("updating URL: %w", err)
    }

    rowsAffected, err := result.RowsAffected()
    if err != nil {
        return false, fmt.Errorf("checking affected rows: %w", err)
    }

    return rowsAffected > 0, nil
}

func (r *URLRepository) Delete(
    ctx context.Context,
    shortCode string,
) (bool, error) {

    query := `
        DELETE FROM urls
        WHERE short_code = $1
    `

    result, err := r.db.ExecContext(
        ctx,
        query,
        shortCode,
    )

    if err != nil {
        return false, fmt.Errorf("deleting URL: %w", err)
    }

    rowsAffected, err := result.RowsAffected()
    if err != nil {
        return false, fmt.Errorf("checking affected rows: %w", err)
    }

    return rowsAffected > 0, nil
}
