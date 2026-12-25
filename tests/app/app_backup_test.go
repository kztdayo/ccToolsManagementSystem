package app_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	. "cctools/internal/app"
)

// pictured is an app with one registered tool that has a picture, and a check
// that the picture is in a backup folder.
func pictured(t *testing.T) (*App, func(dir string) bool) {
	t.Helper()
	a := adminApp(t)
	data, url := redPNG(t)
	code := must(t)(a.AddTool("ペンチ", 1, url))[0]
	return a, func(dir string) bool {
		got, err := os.ReadFile(filepath.Join(dir, "photos", code+".png"))
		return err == nil && bytes.Equal(got, data)
	}
}

func TestTheDailyBackupIncludesThePictures(t *testing.T) {
	a, copied := pictured(t)
	DailyBackupForTest(a)

	dir := DefaultBackupDirForTest(a)
	if _, err := os.Stat(BackupPathForTest(dir, time.Now())); err != nil {
		t.Fatal(err)
	}
	if BackupErrorForTest(a) != "" || !copied(dir) {
		t.Errorf("picture not backed up: %q", BackupErrorForTest(a))
	}
}

// The app may be updated or restarted after today's database copy was made.
func TestPicturesAreBackedUpBesideAnExistingCopy(t *testing.T) {
	a, copied := pictured(t)
	if err := StoreForTest(a).BackupTo(BackupPathForTest(DefaultBackupDirForTest(a), time.Now())); err != nil {
		t.Fatal(err)
	}
	DailyBackupForTest(a)
	if !copied(DefaultBackupDirForTest(a)) {
		t.Error("picture not backed up")
	}
}

func TestAFailedPictureBackupIsShownAndTriedAgain(t *testing.T) {
	a, copied := pictured(t)
	dir := DefaultBackupDirForTest(a)
	blocker := filepath.Join(dir, "photos") // a file where the folder has to be
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	DailyBackupForTest(a)
	if !strings.Contains(BackupErrorForTest(a), "写真") {
		t.Errorf("warning: %q", BackupErrorForTest(a))
	}

	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	DailyBackupForTest(a)
	if BackupErrorForTest(a) != "" || !copied(dir) {
		t.Errorf("not tried again: %q", BackupErrorForTest(a))
	}
}

func TestANewBackupFolderGetsThePicturesAtOnce(t *testing.T) {
	a, copied := pictured(t)
	dir := t.TempDir()
	if err := a.SaveBackupDir(dir); err != nil {
		t.Fatal(err)
	}
	if !copied(dir) {
		t.Error("picture not backed up")
	}
}
