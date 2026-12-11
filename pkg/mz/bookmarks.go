package mz

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var bookmarkInProcessMu sync.Mutex

// BookmarkStore persists local thread reading positions as JSON.
type BookmarkStore struct {
	Path string
}

// DefaultBookmarkStore returns a BookmarkStore using MZ_BOOKMARKS_FILE or UserConfigDir/mz/bookmarks.json.
func DefaultBookmarkStore() (*BookmarkStore, error) {
	if env := strings.TrimSpace(os.Getenv("MZ_BOOKMARKS_FILE")); env != "" {
		return &BookmarkStore{Path: env}, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user config dir: %w", err)
	}
	return &BookmarkStore{Path: filepath.Join(dir, "mz", "bookmarks.json")}, nil
}

// NewBookmarkStore returns a BookmarkStore backed by path.
func NewBookmarkStore(path string) *BookmarkStore {
	return &BookmarkStore{Path: path}
}

func (s *BookmarkStore) withLock(fn func() error) error {
	bookmarkInProcessMu.Lock()
	defer bookmarkInProcessMu.Unlock()

	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create bookmarks dir: %w", err)
	}

	lockPath := s.Path + ".lock"
	deadline := time.Now().Add(5 * time.Second)
	var lockFile *os.File
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			lockFile = f
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return fmt.Errorf("acquire bookmark lock: %w", err)
		}
		if info, statErr := os.Stat(lockPath); statErr == nil && time.Since(info.ModTime()) > 30*time.Second {
			_ = os.Remove(lockPath)
			continue
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout waiting for bookmark lock %s", lockPath)
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = lockFile.Close()
	defer os.Remove(lockPath)

	return fn()
}

// Load reads all saved bookmarks. A missing file returns an empty map without error.
func (s *BookmarkStore) Load() (map[int64]Bookmark, error) {
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[int64]Bookmark{}, nil
		}
		return nil, fmt.Errorf("read bookmarks: %w", err)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return map[int64]Bookmark{}, nil
	}
	var items map[int64]Bookmark
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("parse bookmarks: %w", err)
	}
	if items == nil {
		items = map[int64]Bookmark{}
	}
	for id, bm := range items {
		if bm.ThreadID == 0 {
			bm.ThreadID = id
			items[id] = bm
		}
	}
	return items, nil
}

// Save atomically writes bookmarks to disk using a temporary file in the same directory.
func (s *BookmarkStore) Save(items map[int64]Bookmark) error {
	return s.withLock(func() error {
		return s.saveUnlocked(items)
	})
}

func (s *BookmarkStore) saveUnlocked(items map[int64]Bookmark) error {
	if items == nil {
		items = map[int64]Bookmark{}
	}
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create bookmarks dir: %w", err)
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return fmt.Errorf("encode bookmarks: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, "bookmarks-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp bookmarks file: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write temp bookmarks file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp bookmarks file: %w", err)
	}
	if err := os.Rename(tmpPath, s.Path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace bookmarks file: %w", err)
	}
	return nil
}

// Get returns a single saved bookmark by thread ID.
func (s *BookmarkStore) Get(threadID int64) (Bookmark, bool, error) {
	items, err := s.Load()
	if err != nil {
		return Bookmark{}, false, err
	}
	bm, ok := items[threadID]
	return bm, ok, nil
}

// Upsert inserts or updates a bookmark for bm.ThreadID with cross-goroutine and cross-process locking.
func (s *BookmarkStore) Upsert(bm Bookmark) error {
	if bm.ThreadID < 1 {
		return fmt.Errorf("invalid bookmark thread id: %d", bm.ThreadID)
	}
	if bm.LastSeq < 0 {
		return fmt.Errorf("invalid bookmark last_seq: %d", bm.LastSeq)
	}
	if bm.UpdatedAt.IsZero() {
		bm.UpdatedAt = time.Now().UTC()
	}
	return s.withLock(func() error {
		items, err := s.Load()
		if err != nil {
			return err
		}
		items[bm.ThreadID] = bm
		return s.saveUnlocked(items)
	})
}

// Delete removes the bookmark for threadID and reports whether one existed.
func (s *BookmarkStore) Delete(threadID int64) (bool, error) {
	var existed bool
	err := s.withLock(func() error {
		items, err := s.Load()
		if err != nil {
			return err
		}
		if _, ok := items[threadID]; !ok {
			return nil
		}
		delete(items, threadID)
		if err := s.saveUnlocked(items); err != nil {
			return err
		}
		existed = true
		return nil
	})
	return existed, err
}

// List returns all saved bookmarks sorted by UpdatedAt descending.
func (s *BookmarkStore) List() ([]Bookmark, error) {
	items, err := s.Load()
	if err != nil {
		return nil, err
	}
	out := make([]Bookmark, 0, len(items))
	for _, bm := range items {
		out = append(out, bm)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
		return out[i].ThreadID < out[j].ThreadID
	})
	return out, nil
}
