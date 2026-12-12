package store

import (
	"fmt"
	"time"

	"github.com/JasonHonKL/Myrida/internal/domain"
)

func (s *Store) SaveMonitorLayout(name, configJSON string) (domain.MonitorLayout, error) {
	now := time.Now().UTC()
	_, err := s.db.Exec(`
		INSERT INTO monitor_layouts (name, config_json, created_at, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET
			config_json = excluded.config_json,
			updated_at = excluded.updated_at`,
		name, configJSON, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano),
	)
	if err != nil {
		return domain.MonitorLayout{}, err
	}
	return s.GetMonitorLayoutByName(name)
}

func (s *Store) GetMonitorLayoutByName(name string) (domain.MonitorLayout, error) {
	var layout domain.MonitorLayout
	var created, updated string
	err := s.db.QueryRow(`
		SELECT id, name, config_json, created_at, updated_at FROM monitor_layouts WHERE name = ?`, name,
	).Scan(&layout.ID, &layout.Name, &layout.ConfigJSON, &created, &updated)
	if err != nil {
		return layout, err
	}
	layout.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	layout.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return layout, nil
}

func (s *Store) ListMonitorLayouts() ([]domain.MonitorLayout, error) {
	rows, err := s.db.Query(`
		SELECT id, name, config_json, created_at, updated_at
		FROM monitor_layouts ORDER BY updated_at DESC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.MonitorLayout, 0)
	for rows.Next() {
		var layout domain.MonitorLayout
		var created, updated string
		if err := rows.Scan(&layout.ID, &layout.Name, &layout.ConfigJSON, &created, &updated); err != nil {
			return nil, err
		}
		layout.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		layout.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
		out = append(out, layout)
	}
	return out, rows.Err()
}

func (s *Store) DeleteMonitorLayout(id int64) error {
	res, err := s.db.Exec(`DELETE FROM monitor_layouts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("monitor layout %d not found", id)
	}
	return nil
}
