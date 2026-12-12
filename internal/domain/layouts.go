package domain

import "time"

type MonitorLayout struct {
	ID         int64
	Name       string
	ConfigJSON string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}
