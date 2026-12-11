package store

import (
	"context"
	"time"
)

// TopicFile is a document kept for a topic.
type TopicFile struct {
	TopicID, Path, Kind string
	// Copy is the name of Greenhouse's copy, or "".
	Copy string
	Size int64
	// Modified is the file's time when it was last seen, in nanoseconds.
	Modified int64
	AddedAt  time.Time
	Removed  bool
	// Created when Claude made it, rather than changed a file of the user.
	Created bool
}

// SaveTopicFile adds a document to a topic, or updates it.
func (s *Store) SaveTopicFile(ctx context.Context, f TopicFile) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO topic_files (topic_id, path, kind, copy, size, modified, added_at, removed, created)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (topic_id, path) DO UPDATE SET kind = excluded.kind, copy = excluded.copy,
			size = excluded.size, modified = excluded.modified, removed = excluded.removed, created = excluded.created`,
		f.TopicID, f.Path, f.Kind, f.Copy, f.Size, f.Modified, f.AddedAt.UnixMilli(), f.Removed, f.Created)
	return err
}

// TopicFiles returns the documents of a topic, removed ones included, latest
// first.
func (s *Store) TopicFiles(ctx context.Context, topicID string) ([]TopicFile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT topic_id, path, kind, copy, size, modified, added_at, removed, created
		FROM topic_files WHERE topic_id = ? ORDER BY added_at DESC, path`, topicID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TopicFile
	for rows.Next() {
		var (
			f     TopicFile
			added int64
		)
		if err := rows.Scan(&f.TopicID, &f.Path, &f.Kind, &f.Copy, &f.Size, &f.Modified, &added, &f.Removed, &f.Created); err != nil {
			return nil, err
		}
		f.AddedAt = time.UnixMilli(added)
		out = append(out, f)
	}
	return out, rows.Err()
}

// DeleteTopicFiles forgets the documents of a topic.
func (s *Store) DeleteTopicFiles(ctx context.Context, topicID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM topic_files WHERE topic_id = ?`, topicID)
	return err
}
