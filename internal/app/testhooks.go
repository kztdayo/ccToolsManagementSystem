// The tests are in tests/app, outside this package. These let them reach what
// they need; the program itself does not call them. They are functions, not
// methods: Wails would offer a method of App to the screens.

package app

import (
	"net/http"
	"time"

	"cctools/internal/reminder"
	"cctools/internal/store"
)

var (
	ErrLockedForTest   = errLocked
	ErrNotAdminForTest = errNotAdmin
	ErrBadPINForTest   = errBadPIN
)

// NewForTest is an unlocked app with the admin screen open.
func NewForTest(dir string, st *store.Store) *App {
	return &App{dataDir: dir, st: st, unlocked: true, admin: true}
}

func SetUnlockedForTest(a *App, unlocked bool)           { a.unlocked = unlocked }
func SetAdminForTest(a *App, admin bool)                 { a.admin = admin }
func SetMailForTest(a *App, m reminder.MailApp)          { a.mailApp = m }
func SetCalendarClientForTest(a *App, c *http.Client)    { a.calendarClient = c }
func RefreshCalendarForTest(a *App) error                { return a.refreshCalendar() }
func StoreForTest(a *App) *store.Store                   { return a.st }
func DataDirForTest(a *App) string                       { return a.dataDir }
func BackupErrorForTest(a *App) string                   { return a.backupError }
func PhotoURLForTest(a *App, code string) string         { return a.photos().URL(code) }
func SavePINForTest(a *App, pin string) error            { return a.savePIN(pin) }
func DailyBackupForTest(a *App)                          { a.dailyBackup() }
func DefaultBackupDirForTest(a *App) string              { return a.defaultBackupDir() }
func BackupPathForTest(dir string, day time.Time) string { return backupPath(dir, day) }

// CalendarWaitForTest is how long after a reading the next one is due.
func CalendarWaitForTest(a *App, failed bool) time.Duration { return a.calendarWait(failed) }

// SaveListForTest writes center_tools.json as starting the program does.
func SaveListForTest(a *App) error { return a.saveList() }

func SetPhotoSourceForTest(a *App, dir string) { a.photoSource = dir }
func SourcePhotosForTest() string              { return sourcePhotos() }
