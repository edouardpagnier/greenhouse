package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// ListGreenhouses returns every greenhouse, in the user's order.
func (s *Store) ListGreenhouses(ctx context.Context) ([]domain.Greenhouse, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, color, schedule, created_at, updated_at FROM greenhouses ORDER BY position, created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Greenhouse
	for rows.Next() {
		var (
			h                domain.Greenhouse
			schedule         sql.NullString
			created, updated int64
		)
		if err := rows.Scan(&h.ID, &h.Name, &h.Color, &schedule, &created, &updated); err != nil {
			return nil, err
		}
		if schedule.Valid {
			if err := json.Unmarshal([]byte(schedule.String), &h.Schedule); err != nil {
				return nil, fmt.Errorf("schedule of greenhouse %s: %w", h.ID, err)
			}
		}
		h.CreatedAt, h.UpdatedAt = time.UnixMilli(created), time.UnixMilli(updated)
		out = append(out, h)
	}
	return out, rows.Err()
}

// SaveGreenhouse creates a greenhouse, after the others, or updates it.
func (s *Store) SaveGreenhouse(ctx context.Context, h domain.Greenhouse) error {
	var schedule any
	if h.Schedule != nil {
		b, err := json.Marshal(h.Schedule)
		if err != nil {
			return err
		}
		schedule = string(b)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO greenhouses (id, name, color, position, schedule, created_at, updated_at)
		VALUES (?, ?, ?, (SELECT COALESCE(MAX(position), -1) + 1 FROM greenhouses), ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, color = excluded.color,
			schedule = excluded.schedule, updated_at = excluded.updated_at`,
		h.ID, h.Name, h.Color, schedule, h.CreatedAt.UnixMilli(), h.UpdatedAt.UnixMilli())
	return err
}

// OrderGreenhouses stores the position of each greenhouse.
func (s *Store) OrderGreenhouses(ctx context.Context, ids []string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for i, id := range ids {
			if _, err := tx.ExecContext(ctx, `UPDATE greenhouses SET position = ? WHERE id = ?`, i, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteGreenhouse moves every topic of a greenhouse, harvested ones
// included, to another one, then deletes it. With moveTo "" it must only have
// purged topics left.
func (s *Store) DeleteGreenhouse(ctx context.Context, id, moveTo string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		// Otherwise the foreign key refuses the deletion.
		q, to := `UPDATE topics SET greenhouse_id = ? WHERE greenhouse_id = ?`, any(moveTo)
		if moveTo == "" {
			q, to = q+` AND status = 'purged'`, nil
		}
		if _, err := tx.ExecContext(ctx, q, to, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM greenhouses WHERE id = ?`, id)
		return err
	})
}

func (s *Store) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}
