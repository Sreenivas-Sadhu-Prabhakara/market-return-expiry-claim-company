package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/market-return-expiry-claim-company/internal/returns"
)

// Store keeps the register in memory and on disk in one plain JSON file.
//
// There is no database and no server. The file sits wherever the operator
// points -data at, so it can live in a folder that is already backed up, or on
// a pen drive. Writes go to a temporary file in the same directory and are then
// renamed over the old one, so a crash, a full disk or a closed laptop leaves
// the previous good file intact rather than half of a new one.
//
// The file holds outlet names, batch codes and claim values — somebody's trade.
// It is written with owner-only permissions and nothing in it is ever sent
// anywhere. See the README for exactly who can read it.
type Store struct {
	mu       sync.RWMutex
	path     string
	register *returns.Register
}

// OpenStore loads the data file, or starts an empty register if there is not
// one yet. It does not create the file until something is saved, so running the
// tool to look at it leaves nothing behind.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, register: returns.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return s, nil
	}
	loaded := returns.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		// A parse failure is reported and stops the tool. It is never
		// swallowed into an empty register: starting blank on top of somebody's
		// claim ledger would look like a working tool with no claims in it,
		// which is the worst thing this program could do.
		return nil, fmt.Errorf("the data file %s is not valid JSON and this tool will not start on top of it (fix or move the file): %w", absolute, err)
	}
	loaded.Normalise()
	s.register = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the operator always knows which file they are editing.
func (s *Store) Path() string { return s.path }

// Read runs fn against the register under a read lock. fn must not keep the
// pointer or change anything behind it.
func (s *Store) Read(fn func(r *returns.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// Write runs fn against the register under a write lock and saves the file if
// fn succeeds. Nothing is saved if fn fails.
//
// The domain validates every entry before it is appended, so a rejected entry
// leaves memory untouched as well as the file. A save that fails after a
// successful append is reported to the caller, and the in-memory register is
// reloaded from disk so that what is on screen matches what is in the file.
func (s *Store) Write(fn func(r *returns.Register) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.register); err != nil {
		return err
	}
	if err := s.save(); err != nil {
		s.reloadLocked()
		return err
	}
	return nil
}

// reloadLocked re-reads the file after a failed save, so the operator is never
// shown an entry that is not on disk.
func (s *Store) reloadLocked() {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	loaded := returns.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return
	}
	loaded.Normalise()
	s.register = loaded
}

// save writes the data file atomically: a temporary file in the same directory,
// flushed to disk, then renamed over the target.
func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.register, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	// The register holds somebody's outlets, batches and claim values. It is
	// readable by its owner and nobody else.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
