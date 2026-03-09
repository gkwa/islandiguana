package internal

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const currentSchemaVersion = 1

// Cache is the interface for front matter caching.
type Cache interface {
	GetFrontMatter(absPath string, mtime time.Time) (string, error)
	Save() error
}

type cacheEntry struct {
	mtime       int64 // UnixNano
	frontMatter string
	accessedAt  int64 // Unix seconds
}

type sqliteCache struct {
	db      *sql.DB
	entries map[string]cacheEntry
	dirty   map[string]bool
}

type noopCache struct{}

func dbFilePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "islandiguana", "cache.db"), nil
}

// LoadCache opens the SQLite cache, runs migrations, evicts stale entries,
// and loads all remaining entries into memory.
func LoadCache(evictAfter time.Duration) (Cache, error) {
	path, err := dbFilePath()
	if err != nil {
		return NewNoCache(), err
	}
	return newSQLiteCache(path, evictAfter)
}

func newSQLiteCache(path string, evictAfter time.Duration) (*sqliteCache, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}

	db.Exec("PRAGMA journal_mode=WAL")

	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}

	if err := evict(db, evictAfter); err != nil {
		_ = err // non-fatal
	}

	entries, err := loadAll(db)
	if err != nil {
		db.Close()
		return nil, err
	}

	return &sqliteCache{
		db:      db,
		entries: entries,
		dirty:   make(map[string]bool),
	}, nil
}

func loadAll(db *sql.DB) (map[string]cacheEntry, error) {
	rows, err := db.Query("SELECT path, mtime, front_matter, accessed_at FROM front_matter")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make(map[string]cacheEntry)
	for rows.Next() {
		var path string
		var e cacheEntry
		if err := rows.Scan(&path, &e.mtime, &e.frontMatter, &e.accessedAt); err != nil {
			return nil, err
		}
		entries[path] = e
	}
	return entries, rows.Err()
}

func migrate(db *sql.DB) error {
	var version int
	db.QueryRow("PRAGMA user_version").Scan(&version)

	migrations := []string{
		// version 1
		`CREATE TABLE IF NOT EXISTS front_matter (
			path         TEXT    PRIMARY KEY,
			mtime        INTEGER NOT NULL,
			front_matter TEXT    NOT NULL,
			accessed_at  INTEGER NOT NULL
		)`,
	}

	for i := version; i < len(migrations); i++ {
		if _, err := db.Exec(migrations[i]); err != nil {
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			return err
		}
	}
	return nil
}

func evict(db *sql.DB, evictAfter time.Duration) error {
	cutoff := time.Now().Add(-evictAfter).Unix()
	_, err := db.Exec("DELETE FROM front_matter WHERE accessed_at < ?", cutoff)
	return err
}

// GetFrontMatter returns front matter from the in-memory map if the mtime
// matches, otherwise reads the file, updates the map, and marks it dirty.
func (c *sqliteCache) GetFrontMatter(absPath string, mtime time.Time) (string, error) {
	mtimeNano := mtime.UnixNano()

	if e, ok := c.entries[absPath]; ok && e.mtime == mtimeNano {
		return e.frontMatter, nil
	}

	fm, err := Extract(absPath)
	if err != nil {
		return "", err
	}

	c.entries[absPath] = cacheEntry{
		mtime:       mtimeNano,
		frontMatter: fm,
		accessedAt:  time.Now().Unix(),
	}
	c.dirty[absPath] = true
	return fm, nil
}

// Save flushes dirty entries to SQLite in a single transaction, then closes
// the database.
func (c *sqliteCache) Save() error {
	defer c.db.Close()

	if len(c.dirty) == 0 {
		return nil
	}

	tx, err := c.db.Begin()
	if err != nil {
		return err
	}

	stmt, err := tx.Prepare(
		`INSERT INTO front_matter (path, mtime, front_matter, accessed_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(path) DO UPDATE SET
		   mtime=excluded.mtime,
		   front_matter=excluded.front_matter,
		   accessed_at=excluded.accessed_at`,
	)
	if err != nil {
		tx.Rollback()
		return err
	}
	defer stmt.Close()

	for path := range c.dirty {
		e := c.entries[path]
		if _, err := stmt.Exec(path, e.mtime, e.frontMatter, e.accessedAt); err != nil {
			tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

// NewNoCache returns a Cache that reads files directly without any persistence.
func NewNoCache() Cache {
	return noopCache{}
}

func (noopCache) GetFrontMatter(absPath string, mtime time.Time) (string, error) {
	return Extract(absPath)
}

func (noopCache) Save() error {
	return nil
}
