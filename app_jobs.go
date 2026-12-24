package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

// The web page is updated at :00 and :30.
const publishEvery = 30 * time.Minute

// runScheduler polls rather than sleeping until a set time, so that nothing is
// missed after the PC wakes from sleep.
func (a *App) runScheduler() {
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	var published time.Time
	for {
		a.runJobs(&published)
		select {
		case <-a.stop:
			return
		case <-tick.C:
		}
	}
}

func (a *App) runJobs(published *time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.st == nil {
		return
	}

	ran, err := a.st.RunDueCheck()
	if err != nil {
		log.Print("朝夕の確認に失敗: ", err)
	}
	if ran {
		a.changed()
	}

	// At start-up and then once per half hour. A failure is retried next time.
	if slot := time.Now().Truncate(publishEvery); !slot.Equal(*published) {
		*published = slot
		if _, err := a.pub.Publish(); err != nil {
			log.Print("Webページの更新に失敗: ", err)
		}
	}

	a.dailyBackup()
}

func (a *App) defaultBackupDir() string { return filepath.Join(a.dataDir, "backup") }

func backupPath(dir string, day time.Time) string {
	return filepath.Join(dir, "cctools-"+day.Format("2006-01-02")+".db")
}

// backupPictures puts the pictures beside the database copy at path.
func (a *App) backupPictures(path string) error {
	if err := a.photos().CopyTo(filepath.Join(filepath.Dir(path), "photos")); err != nil {
		return fmt.Errorf("写真をコピーできません: %w", err)
	}
	a.picturesBackedUp = path
	return nil
}

// dailyBackup copies the database and the pictures once a day. A failure is
// shown on the daily check screen and tried again.
func (a *App) dailyBackup() {
	dir, err := a.st.Setting(settingBackup)
	if err == nil {
		if dir == "" {
			dir = a.defaultBackupDir()
		}
		path := backupPath(dir, time.Now())
		_, statErr := os.Stat(path)
		copied := statErr == nil
		// The pictures are checked again after a start, even if the database was
		// already copied today.
		if copied && a.picturesBackedUp == path {
			return
		}
		if !copied {
			err = a.st.BackupTo(path)
		}
		if err == nil {
			err = a.backupPictures(path)
		}
	}
	a.backupError = ""
	if err != nil {
		a.backupError = "バックアップに失敗しています: " + err.Error()
		log.Print(a.backupError)
	}
}
