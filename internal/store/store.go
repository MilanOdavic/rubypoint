package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql seed.sql
var sqlFiles embed.FS

type Part struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Status    string  `json:"status"`
	Supplier  string  `json:"supplier"`
	Material  string  `json:"material"`
	Weight    float64 `json:"weight"`
	Critical  bool    `json:"critical"`
	UpdatedAt string  `json:"updated_at"`
}

type Stats struct {
	PartsCount int `json:"parts_count"`
	AuditCount int `json:"audit_count"`
}

type Store struct {
	db *sql.DB
}

func New(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Reset(ctx context.Context) error {
	schema, err := sqlFiles.ReadFile("schema.sql")
	if err != nil {
		return err
	}
	seed, err := sqlFiles.ReadFile("seed.sql")
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, "DROP TABLE IF EXISTS idempotency_keys"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DROP TABLE IF EXISTS part_status_audit"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DROP TABLE IF EXISTS parts"); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, string(schema)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, string(seed)); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) GetStats(ctx context.Context) (*Stats, error) {
	var stats Stats
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM parts").Scan(&stats.PartsCount)
	if err != nil {
		return nil, err
	}
	err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM part_status_audit").Scan(&stats.AuditCount)
	if err != nil {
		return nil, err
	}
	return &stats, nil
}

func (s *Store) ListParts(ctx context.Context) ([]Part, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, status, supplier, material, weight, critical, updated_at FROM parts ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var parts []Part
	for rows.Next() {
		var p Part
		var critical int
		if err := rows.Scan(&p.ID, &p.Name, &p.Status, &p.Supplier, &p.Material, &p.Weight, &critical, &p.UpdatedAt); err != nil {
			return nil, err
		}
		p.Critical = critical == 1
		parts = append(parts, p)
	}
	return parts, rows.Err()
}

func (s *Store) GetPart(ctx context.Context, id string) (*Part, error) {
	var p Part
	var critical int
	err := s.db.QueryRowContext(ctx, "SELECT id, name, status, supplier, material, weight, critical, updated_at FROM parts WHERE id = ?", id).
		Scan(&p.ID, &p.Name, &p.Status, &p.Supplier, &p.Material, &p.Weight, &critical, &p.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Critical = critical == 1
	return &p, nil
}

func (s *Store) UpdatePartStatus(ctx context.Context, id, newStatus, requestID string) error {
	return s.UpdatePartStatusIdempotent(ctx, id, newStatus, requestID, "")
}

func (s *Store) UpdatePartStatusIdempotent(ctx context.Context, id, newStatus, requestID, idempotencyKey string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if idempotencyKey != "" {
		var existingPartID string
		err = tx.QueryRowContext(ctx, "SELECT part_id FROM idempotency_keys WHERE key = ?", idempotencyKey).Scan(&existingPartID)
		if err == nil {
			if existingPartID == id {
				return nil // Already processed
			}
			return fmt.Errorf("idempotency key used for different part")
		} else if err != sql.ErrNoRows {
			return err
		}
	}

	var oldStatus string
	err = tx.QueryRowContext(ctx, "SELECT status FROM parts WHERE id = ?", id).Scan(&oldStatus)
	if err == sql.ErrNoRows {
		return fmt.Errorf("part not found")
	}
	if err != nil {
		return err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	_, err = tx.ExecContext(ctx, "UPDATE parts SET status = ?, updated_at = ? WHERE id = ?", newStatus, now, id)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, "INSERT INTO part_status_audit (part_id, old_status, new_status, changed_at, request_id) VALUES (?, ?, ?, ?, ?)",
		id, oldStatus, newStatus, now, requestID)
	if err != nil {
		return err
	}

	if idempotencyKey != "" {
		_, err = tx.ExecContext(ctx, "INSERT INTO idempotency_keys (key, part_id, created_at) VALUES (?, ?, ?)",
			idempotencyKey, id, now)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}
