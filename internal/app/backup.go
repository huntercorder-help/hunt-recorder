package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Backup writes the records into a folder the player chose.
func (a *App) Backup(folder string) (string, error) {
	st, err := os.Stat(folder)
	if err != nil || !st.IsDir() {
		return "", errors.New("that folder cannot be used")
	}
	base := filepath.Join(folder, "Hunt Recorder backup "+time.Now().Format("2006-01-02"))
	file := base + ".zip"
	for i := 2; ; i++ {
		if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
			break
		}
		file = fmt.Sprintf("%s (%d).zip", base, i)
	}
	if err := a.store.Backup(file, Version); err != nil {
		return "", fmt.Errorf("the backup could not be written: %w", err)
	}
	a.Log.Printf("backup written to %s", file)
	return file, nil
}

// Restore adds the records of a backup to the ones here.
func (a *App) Restore(file string) (added, known int, err error) {
	added, known, err = a.store.Restore(file)
	a.Log.Printf("restored %s: %d added, %d already here, %v", file, added, known, err)
	a.changed()
	return
}

const keepBackups = 5

// dailyBackup keeps a few recent copies of the records in the app's own folder.
// They help if notes get damaged, not if the whole drive is lost.
func (a *App) dailyBackup() {
	dir := filepath.Join(a.Data, "backups")
	for {
		file := filepath.Join(dir, time.Now().Format("2006-01-02")+".zip")
		if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) && a.hasRecords() {
			os.MkdirAll(dir, 0o755)
			if err := a.store.Backup(file, Version); err != nil {
				a.Log.Printf("daily backup: %v", err)
			}
			old, _ := filepath.Glob(filepath.Join(dir, "20*.zip"))
			sort.Strings(old)
			for len(old) > keepBackups {
				os.Remove(old[0])
				old = old[1:]
			}
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

func (a *App) hasRecords() bool {
	for _, x := range a.store.All() {
		if len(x.Hunts) > 0 {
			return true
		}
	}
	return false
}
