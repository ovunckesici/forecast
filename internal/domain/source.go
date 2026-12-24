package domain

import "time"

type SourceFile struct {
	ID           string       `json:"id"`
	Path         string       `json:"path"`
	Name         string       `json:"name"`
	Format       SourceFormat `json:"format"`
	Size         int64        `json:"size"`
	Status       SourceStatus `json:"status"`
	ModifiedAt   time.Time    `json:"modified_at"`
	DiscoveredAt time.Time    `json:"discovered_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
	IndexedAt    *time.Time   `json:"indexed_at"`
	PublishedAt  *time.Time   `json:"published_at"`
	Fingerprint  Fingerprint  `json:"fingerprint"`
}
