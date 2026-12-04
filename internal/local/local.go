// Package local keeps the shelf and the issue index in one SQLite file.
package local

import (
	"context"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"kite/internal/catalog"
	"kite/internal/shelf"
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
	// WAL + synchronous=NORMAL turns per-write fsyncs into fast sequential
	// WAL appends and lets reads run concurrently with writes.
	_, _ = sql.Query(ctx, `PRAGMA journal_mode = WAL`)
	_, _ = sql.Execute(ctx, `PRAGMA synchronous = NORMAL`)
	_, _ = sql.Execute(ctx, `PRAGMA temp_store = MEMORY`)
	_, _ = sql.Execute(ctx, `PRAGMA cache_size = -16000`)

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
	if n, ok := row[2].(int64); ok && n != 0 {
		fetched = time.Unix(0, n)
	}
	return body, fetched, etag, true, nil
}

// LoadAll reads up to limit cached shelf entries in one query. complete is
// true when every row in the table was returned.
func (d *DB) LoadAll(limit int) ([]shelf.StoredEntry, bool, error) {
	if limit <= 0 {
		limit = 2000
	}
	rows, err := d.sql.Query(context.Background(),
		`SELECT key, body, etag, fetched FROM entry ORDER BY fetched DESC LIMIT ?`, limit+1)
	if err != nil {
		return nil, false, err
	}
	complete := len(rows.Values) <= limit
	n := len(rows.Values)
	if n > limit {
		n = limit
	}
	out := make([]shelf.StoredEntry, 0, n)
	for i := 0; i < n; i++ {
		row := rows.Values[i]
		body, _ := asBytes(row[1])
		var fetched time.Time
		if ts, ok := row[3].(int64); ok && ts != 0 {
			fetched = time.Unix(0, ts)
		}
		out = append(out, shelf.StoredEntry{
			Key:     str(row[0]),
			Body:    body,
			ETag:    str(row[2]),
			Fetched: fetched,
		})
	}
	return out, complete, nil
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

// SaveBatch writes multiple shelf entries in a single transaction using
// multi-row inserts to minimize SQLite statement overhead.
func (d *DB) SaveBatch(entries []shelf.StoredEntry) error {
	if len(entries) == 0 {
		return nil
	}
	const chunk = 64
	stmts := make([]sqlite.Statement, 0, (len(entries)+chunk-1)/chunk)
	for start := 0; start < len(entries); start += chunk {
		end := start + chunk
		if end > len(entries) {
			end = len(entries)
		}
		part := entries[start:end]
		var sqlBuf []byte
		sqlBuf = append(sqlBuf, "INSERT INTO entry(key, body, etag, fetched) VALUES "...)
		args := make([]any, 0, len(part)*4)
		for i, it := range part {
			if i > 0 {
				sqlBuf = append(sqlBuf, ',')
			}
			sqlBuf = append(sqlBuf, "(?,?,?,?)"...)
			var n int64
			if !it.Fetched.IsZero() {
				n = it.Fetched.UnixNano()
			}
			args = append(args, it.Key, it.Body, it.ETag, n)
		}
		sqlBuf = append(sqlBuf, " ON CONFLICT(key) DO UPDATE SET body=excluded.body, etag=excluded.etag, fetched=excluded.fetched"...)
		stmts = append(stmts, sqlite.Statement{SQL: string(sqlBuf), Args: args})
	}
	if len(stmts) == 1 {
		_, err := d.sql.Execute(context.Background(), stmts[0].SQL, stmts[0].Args...)
		return err
	}
	_, err := d.sql.Transaction(context.Background(), stmts)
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

// SaveIssues upserts palette rows using multi-row inserts.
func (d *DB) SaveIssues(items []catalog.Item) error {
	if len(items) == 0 {
		return nil
	}
	const chunk = 64
	stmts := make([]sqlite.Statement, 0, (len(items)+chunk-1)/chunk)
	for start := 0; start < len(items); start += chunk {
		end := start + chunk
		if end > len(items) {
			end = len(items)
		}
		part := items[start:end]
		var sqlBuf []byte
		sqlBuf = append(sqlBuf, "INSERT INTO issue(key, summary, status, category, project, type, assignee, updated) VALUES "...)
		args := make([]any, 0, len(part)*8)
		for i, it := range part {
			if i > 0 {
				sqlBuf = append(sqlBuf, ',')
			}
			sqlBuf = append(sqlBuf, "(?,?,?,?,?,?,?,?)"...)
			var n int64
			if !it.Updated.IsZero() {
				n = it.Updated.UnixNano()
			}
			args = append(args, it.Key, it.Summary, it.Status, it.Category, it.Project, it.Type, it.Assignee, n)
		}
		sqlBuf = append(sqlBuf, " ON CONFLICT(key) DO UPDATE SET summary=excluded.summary, status=excluded.status, category=excluded.category, project=excluded.project, type=excluded.type, assignee=excluded.assignee, updated=excluded.updated"...)
		stmts = append(stmts, sqlite.Statement{SQL: string(sqlBuf), Args: args})
	}
	if len(stmts) == 1 {
		_, err := d.sql.Execute(context.Background(), stmts[0].SQL, stmts[0].Args...)
		return err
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
