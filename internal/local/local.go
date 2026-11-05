// Package local keeps the shelf and the issue index in one SQLite file.
package local

import (
	"context"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"kite/internal/catalog"
)

// DB is the on-disk cache.
type DB struct {
	sql *sqlite.DB
}

// Open opens path, creating the tables. The parent directory must exist.
func Open(ctx context.Context, path string) (*DB, error) {
	sql, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		return nil, err
	}
	db := &DB{sql: sql}
	_, err = sql.Execute(ctx, `CREATE TABLE IF NOT EXISTS entry (
		key TEXT PRIMARY KEY,
		body BLOB NOT NULL,
		etag TEXT NOT NULL DEFAULT '',
		fetched INTEGER NOT NULL
	)`)
	if err != nil {
		sql.Close()
		return nil, err
	}
	_, err = sql.Execute(ctx, `CREATE TABLE IF NOT EXISTS issue (
		key TEXT PRIMARY KEY,
		summary TEXT NOT NULL,
		status TEXT NOT NULL,
		category TEXT NOT NULL,
		project TEXT NOT NULL,
		type TEXT NOT NULL,
		assignee TEXT NOT NULL,
		updated INTEGER NOT NULL
	)`)
	if err != nil {
		sql.Close()
		return nil, err
	}
	return db, nil
}

// Close closes the database.
func (d *DB) Close() error {
	if d == nil || d.sql == nil {
		return nil
	}
	return d.sql.Close()
}

// Load reads one shelf entry.
func (d *DB) Load(key string) (body []byte, fetched time.Time, etag string, ok bool, err error) {
	rows, err := d.sql.Query(context.Background(), `SELECT body, etag, fetched FROM entry WHERE key = ?`, key)
	if err != nil {
		return nil, time.Time{}, "", false, err
	}
	if len(rows.Values) == 0 {
		return nil, time.Time{}, "", false, nil
	}
	row := rows.Values[0]
	body, _ = asBytes(row[0])
	etag, _ = row[1].(string)
	if n, ok := row[2].(int64); ok {
		fetched = time.Unix(0, n)
		if n == 0 {
			fetched = time.Time{}
		}
	}
	return body, fetched, etag, true, nil
}

// Save writes one shelf entry.
func (d *DB) Save(key string, body []byte, fetched time.Time, etag string) error {
	var n int64
	if !fetched.IsZero() {
		n = fetched.UnixNano()
	}
	_, err := d.sql.Execute(context.Background(),
		`INSERT INTO entry(key, body, etag, fetched) VALUES (?, ?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET body = excluded.body, etag = excluded.etag, fetched = excluded.fetched`,
		key, body, etag, n)
	return err
}

// Issues loads the palette index.
func (d *DB) Issues() ([]catalog.Item, error) {
	rows, err := d.sql.Query(context.Background(), `SELECT key, summary, status, category, project, type, assignee, updated FROM issue`)
	if err != nil {
		return nil, err
	}
	out := make([]catalog.Item, 0, len(rows.Values))
	for _, row := range rows.Values {
		it := catalog.Item{
			Key: str(row[0]), Summary: str(row[1]), Status: str(row[2]), Category: str(row[3]),
			Project: str(row[4]), Type: str(row[5]), Assignee: str(row[6]),
		}
		if n, ok := row[7].(int64); ok && n != 0 {
			it.Updated = time.Unix(0, n)
		}
		out = append(out, it)
	}
	return out, nil
}

// SaveIssues upserts palette rows.
func (d *DB) SaveIssues(items []catalog.Item) error {
	if len(items) == 0 {
		return nil
	}
	stmts := make([]sqlite.Statement, len(items))
	for i, it := range items {
		var n int64
		if !it.Updated.IsZero() {
			n = it.Updated.UnixNano()
		}
		stmts[i] = sqlite.Statement{
			SQL: `INSERT INTO issue(key, summary, status, category, project, type, assignee, updated)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(key) DO UPDATE SET
					summary = excluded.summary, status = excluded.status, category = excluded.category,
					project = excluded.project, type = excluded.type, assignee = excluded.assignee, updated = excluded.updated`,
			Args: []any{it.Key, it.Summary, it.Status, it.Category, it.Project, it.Type, it.Assignee, n},
		}
	}
	_, err := d.sql.Transaction(context.Background(), stmts)
	return err
}

func asBytes(v any) ([]byte, bool) {
	switch t := v.(type) {
	case []byte:
		return t, true
	case string:
		return []byte(t), true
	default:
		return nil, false
	}
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
