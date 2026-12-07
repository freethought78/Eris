package main

// Backups off the machine (DESIGN.md 16.28): once a day a server with
// outside storage copies its database there, encrypted with its own backup
// key. The database holds the files' keys, so a backup readable with the
// storage's key alone would undo the files' encryption: the backup key lives
// only in the data folder (backup.key), and the owner keeps a copy somewhere
// else to restore from. The bucket deletes copies after 30 days.
//
// Opening one: eris-server -open-backup eris-2026-12-07.db.enc -backup-key backup.key
// writes eris-2026-12-07.db beside it.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (s *Store) backupKeyPath() string { return filepath.Join(s.dir, "backup.key") }

// backupKey: this server's backup key, made the first time.
func (s *Store) backupKey() (string, error) {
	if b, err := os.ReadFile(s.backupKeyPath()); err == nil {
		return strings.TrimSpace(string(b)), nil
	}
	k := newFileKey()
	if err := os.WriteFile(s.backupKeyPath(), []byte(k+"\n"), 0o600); err != nil {
		return "", err
	}
	log.Printf("backup: made a backup key (%s): keep a copy somewhere else, or the backups can't be opened", s.backupKeyPath())
	return k, nil
}

func (s *Store) backupNightly(r *r2Store) {
	time.Sleep(10 * time.Minute) // not while starting up
	for {
		if err := s.backup(r, time.Now()); err != nil {
			log.Printf("backup: %v (trying again in a day)", err)
		}
		time.Sleep(24 * time.Hour)
	}
}

// backup sends one copy of the database; it gives back its name.
func (s *Store) backup(r *r2Store, now time.Time) error {
	key, err := s.backupKey()
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "backup-copy.db")
	os.Remove(tmp)
	defer os.Remove(tmp)
	if _, err := s.db.Exec(`VACUUM INTO ?`, tmp); err != nil {
		return fmt.Errorf("copying the database: %v", err)
	}
	plain, err := os.ReadFile(tmp)
	if err != nil {
		return err
	}
	sealed, err := efileSeal(key, plain)
	if err != nil {
		return err
	}
	name := r.object("eris-" + now.UTC().Format("2006-01-02") + ".db.enc")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := r.put(ctx, r.backups, name, sealed); err != nil {
		return err
	}
	log.Printf("backup: %s (%d KB) in %s", name, len(sealed)>>10, r.backups)
	return nil
}

// openBackup decrypts a backup with its key file.
func openBackup(path, keyFile string) (string, error) {
	k, err := os.ReadFile(keyFile)
	if err != nil {
		return "", err
	}
	sealed, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	plain, err := efileOpen(strings.TrimSpace(string(k)), sealed)
	if err != nil {
		return "", err
	}
	out := strings.TrimSuffix(path, ".enc")
	if out == path {
		return "", errors.New("a backup's name ends in .enc")
	}
	return out, os.WriteFile(out, plain, 0o600)
}
