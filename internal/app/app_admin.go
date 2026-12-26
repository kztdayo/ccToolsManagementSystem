package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cctools/internal/photo"
	"cctools/internal/store"
	"cctools/internal/userdb"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	settingBackup = "backup_dir"
)

// CheckBoard is everything on the morning and evening check screen.
type CheckBoard struct {
	Loans         []store.Loan  `json:"loans"`
	History       []store.Check `json:"history"`
	Shelves       []store.Shelf `json:"shelves"`
	MissingMonths []string      `json:"missingMonths"`
	Warnings      []string      `json:"warnings"`
}

// HolidayMonth is one month of the holiday calendar.
type HolidayMonth struct {
	Registered bool                `json:"registered"`
	Days       []store.Holiday     `json:"days"`
	Calendar   []store.CalendarDay `json:"calendar"` // read from the university's calendar
}

// Settings is what staff can configure.
type Settings struct {
	BackupDir        string `json:"backupDir"`
	DefaultBackupDir string `json:"defaultBackupDir"`
	UserDB           string `json:"userDb"`      // chosen on the screen; "" = default
	UserDBInUse      string `json:"userDbInUse"` // the file that is read
	MailSubject      string `json:"mailSubject"` // text of the reminder mails
	MailBody         string `json:"mailBody"`

	Calendar CalendarStatus `json:"calendar"`
}

// guarded runs f if guard allows it, holding the lock.
func guarded[T any](a *App, guard func() error, f func() (T, error)) (T, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := guard(); err != nil {
		var zero T
		return zero, err
	}
	return f()
}

// admin runs f for the loan list and the admin screen, which need the password.
func admin[T any](a *App, f func() (T, error)) (T, error) {
	return guarded(a, a.manage, f)
}

// staff runs f for the other staff screens, open once the app is unlocked.
func staff[T any](a *App, f func() (T, error)) (T, error) {
	return guarded(a, a.kiosk, f)
}

func (a *App) adminDo(f func() error) error {
	_, err := admin(a, func() (struct{}, error) { return struct{}{}, f() })
	return err
}

func (a *App) staffDo(f func() error) error {
	_, err := staff(a, func() (struct{}, error) { return struct{}{}, f() })
	return err
}

// Items lists every unit for the tool list.
func (a *App) Items() ([]store.Item, error) {
	return staff(a, func() ([]store.Item, error) {
		list, err := a.st.Items()
		folder := a.photos()
		for i := range list {
			list[i].Photo = folder.URL(list[i].JAN)
		}
		return list, err
	})
}

// Tools lists every tool kind.
func (a *App) Tools() ([]store.Tool, error) {
	return staff(a, func() ([]store.Tool, error) { return a.st.Tools() })
}

// AddTool registers units that get a label. picture is a PNG data URL made by
// the screen, or "".
func (a *App) AddTool(name string, count int, picture string) ([]string, error) {
	return staff(a, func() ([]string, error) { return a.addTool(name, count, true, picture) })
}

// AddCodelessTool registers units that cannot be labelled. A new tool needs a
// picture, because the borrowing screen shows it instead of a code.
func (a *App) AddCodelessTool(name string, count int, picture string) ([]string, error) {
	return staff(a, func() ([]string, error) { return a.addTool(name, count, false, picture) })
}

// addTool registers the units and saves their pictures. Call it with mu held.
func (a *App) addTool(name string, count int, hasCode bool, picture string) ([]string, error) {
	var data []byte
	if picture != "" {
		var err error
		if data, err = photo.Decode(picture); err != nil {
			return nil, err
		}
	}
	name = strings.TrimSpace(name)
	items, err := a.st.Items()
	if err != nil {
		return nil, err
	}
	var existing []string
	for _, it := range items {
		if it.Name == name {
			existing = append(existing, it.JAN)
		}
	}
	if !hasCode && data == nil && existing == nil {
		return nil, errors.New("写真を選んでください")
	}
	if err := a.reserveNumbers(); err != nil {
		return nil, err
	}
	codes, err := a.st.AddTool(name, count, hasCode)
	if err != nil {
		return nil, err
	}
	if err := a.photos().Give(data, codes, existing); err != nil {
		return nil, fmt.Errorf("工具は登録しましたが、写真を保存できませんでした: %w", err)
	}
	if err := a.savePictured(name, data); err != nil {
		return nil, err
	}
	return codes, nil
}

// photoFolder is where the pictures of a data folder are.
func photoFolder(dataDir string) photo.Folder {
	return photo.Folder(filepath.Join(dataDir, "photos"))
}

func (a *App) photos() photo.Folder { return photoFolder(a.dataDir) }

// SetToolPhoto puts a picture on every unit of a registered tool, replacing the
// ones they have. picture is a PNG data URL made by the screen.
func (a *App) SetToolPhoto(toolID int64, picture string) error {
	return a.staffDo(func() error {
		if picture == "" {
			return errors.New("写真を選んでください")
		}
		data, err := photo.Decode(picture)
		if err != nil {
			return err
		}
		items, err := a.st.Items()
		if err != nil {
			return err
		}
		var name string
		var codes []string
		for _, it := range items {
			if it.ToolID == toolID {
				name, codes = it.Name, append(codes, it.JAN)
			}
		}
		if codes == nil {
			return errors.New("登録されていない工具です")
		}
		if err := a.photos().Give(data, nil, codes); err != nil {
			return err
		}
		return a.savePictured(name, data)
	})
}

// SetToolLocation records where a tool is kept.
func (a *App) SetToolLocation(toolID int64, location string) error {
	return a.changeTool(func() error { return a.st.SetToolLocation(toolID, location) })
}

// SetItemStatus marks a unit lost, under repair or back in stock.
func (a *App) SetItemStatus(code, status string) error {
	return a.staffDo(func() error { return a.st.SetItemStatus(code, status) })
}

// DeleteUnits takes units off the tool list, with their pictures; the backup
// keeps its copies. The password is asked for every time; it does not open the
// admin screens.
func (a *App) DeleteUnits(codes []string, pin string) error {
	return a.staffDo(func() error {
		if err := a.checkPIN(pin); err != nil {
			return err
		}
		if err := a.st.DeleteUnits(codes); err != nil {
			return err
		}
		left := a.photos().Remove(codes)
		if err := a.saveList(); err != nil {
			return err
		}
		if left != nil {
			return fmt.Errorf("工具は削除しましたが、写真を消せませんでした: %w", left)
		}
		return nil
	})
}

// ManualReturn returns a unit for someone who did not scan it.
func (a *App) ManualReturn(code string) error {
	return a.staffDo(func() error {
		_, _, err := a.st.Return(code)
		return err
	})
}

// Loans lists who has what, for the loan list.
func (a *App) Loans() ([]store.Loan, error) {
	return admin(a, func() ([]store.Loan, error) { return a.st.OpenLoans() })
}

func (a *App) people() ([]userdb.Person, error) {
	f, err := a.userDB()
	if err != nil {
		return nil, err
	}
	return f.All()
}

// SaveUserDB sets which ccgateman database is read ("" means the default) and
// reports how many people are in it. A file that cannot be read is not saved.
func (a *App) SaveUserDB(path string) (int, error) {
	return admin(a, func() (int, error) {
		// "Copy as path" in Explorer puts quotes around it.
		path = strings.Trim(strings.TrimSpace(path), `"`)
		if path != "" {
			if !filepath.IsAbs(path) {
				return 0, errors.New("ファイルの場所は、ドライブ名から指定してください")
			}
			if _, err := userdb.File(path).All(); err != nil {
				return 0, err
			}
		}
		if err := a.st.SetSetting(settingUserDB, path); err != nil {
			return 0, err
		}
		if err := a.useUserDB(); err != nil {
			return 0, err
		}
		people, err := a.people()
		return len(people), err
	})
}

// CheckBoard returns the open loans, past checks and shelf counts.
func (a *App) CheckBoard() (CheckBoard, error) {
	return staff(a, func() (CheckBoard, error) {
		b := CheckBoard{MissingMonths: []string{}, Warnings: []string{}}
		var err error
		if b.Loans, err = a.st.OpenLoans(); err != nil {
			return b, err
		}
		if b.History, err = a.st.Checks(30); err != nil {
			return b, err
		}
		if b.Shelves, err = a.st.Shelves(); err != nil {
			return b, err
		}
		now := time.Now()
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		for _, m := range []time.Time{first, first.AddDate(0, 1, 0)} {
			month := m.Format("2006-01")
			m, err := a.holidayMonth(month)
			if err != nil {
				return b, err
			}
			if !m.Registered {
				b.MissingMonths = append(b.MissingMonths, month)
			}
		}
		dir, err := a.st.Setting(settingBackup)
		if err != nil {
			return b, err
		}
		if dir == "" {
			b.Warnings = append(b.Warnings, "バックアップ先がこのPCのデータと同じ場所です。「管理」→「設定」で別のドライブを指定してください。")
		}
		if _, err := a.people(); err != nil {
			b.Warnings = append(b.Warnings, err.Error())
		}
		for _, w := range []string{a.backupError, a.webError, a.calendarWarning} {
			if w != "" {
				b.Warnings = append(b.Warnings, w)
			}
		}
		return b, nil
	})
}

// SaveShelfCount records the shelves whose counted number differs.
func (a *App) SaveShelfCount(counts map[string]int) ([]store.ShelfMismatch, error) {
	return staff(a, func() ([]store.ShelfMismatch, error) { return a.st.SaveShelfCount(counts) })
}

// HolidayMonth returns the days of a month given as "2006-01".
func (a *App) HolidayMonth(month string) (HolidayMonth, error) {
	return staff(a, func() (HolidayMonth, error) { return a.holidayMonth(month) })
}

// holidayMonth gathers a month. It counts as registered when staff have saved
// it, or when the university's calendar has days in it. Call it with mu held.
func (a *App) holidayMonth(month string) (HolidayMonth, error) {
	saved, days, err := a.st.HolidayMonth(month)
	if err != nil {
		return HolidayMonth{}, err
	}
	calendar, err := a.st.CalendarDays(month)
	return HolidayMonth{Registered: saved || len(calendar) > 0, Days: days, Calendar: calendar}, err
}

// SaveHolidayMonth replaces the days of a month.
func (a *App) SaveHolidayMonth(month string, days []store.Holiday) error {
	return a.staffDo(func() error { return a.st.SaveHolidayMonth(month, days) })
}

// Settings returns the configurable values.
func (a *App) Settings() (Settings, error) {
	return admin(a, func() (Settings, error) {
		dir, err := a.st.Setting(settingBackup)
		if err != nil {
			return Settings{}, err
		}
		userDB, err := a.st.Setting(settingUserDB)
		if err != nil {
			return Settings{}, err
		}
		inUse, err := a.userDB()
		if err != nil {
			return Settings{}, err
		}
		calendar, err := a.calendarStatus()
		if err != nil {
			return Settings{}, err
		}
		mail, err := a.mailTemplate()
		return Settings{
			BackupDir:        dir,
			DefaultBackupDir: a.defaultBackupDir(),
			UserDB:           userDB,
			UserDBInUse:      string(inUse),
			MailSubject:      mail.Subject,
			MailBody:         mail.Body,
			Calendar:         calendar,
		}, err
	})
}

// SaveBackupDir sets where the daily copy goes and makes one at once, so that a
// folder that cannot be written is noticed. "" means the default folder.
func (a *App) SaveBackupDir(dir string) error {
	return a.adminDo(func() error {
		dir = strings.TrimSpace(dir)
		if dir != "" {
			if info, err := os.Stat(dir); err != nil || !info.IsDir() || !filepath.IsAbs(dir) {
				return errors.New("フォルダが見つかりません")
			}
		}
		target := dir
		if target == "" {
			target = a.defaultBackupDir()
		}
		path := backupPath(target, time.Now())
		err := a.st.BackupTo(path)
		if err == nil {
			err = a.backupPictures(path)
		}
		if err != nil {
			return errors.New("このフォルダにはバックアップできません: " + err.Error())
		}
		a.backupError = ""
		return a.st.SetSetting(settingBackup, dir)
	})
}

func (a *App) isAdmin() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.manage()
}

// The dialogs below are shown without the lock, so scheduled jobs keep running.

// ChooseUserDB asks for ccgateman's database file.
func (a *App) ChooseUserDB() (string, error) {
	if err := a.isAdmin(); err != nil {
		return "", err
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "ccgateman の利用者DB（osuccgate.db）",
		Filters: []runtime.FileFilter{{DisplayName: "データベース (*.db)", Pattern: "*.db"}},
	})
}

// ChooseBackupDir asks for a folder.
func (a *App) ChooseBackupDir() (string, error) {
	if err := a.isAdmin(); err != nil {
		return "", err
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "バックアップ先のフォルダ"})
}

// ExportCSV saves the lending history. It returns "" when cancelled.
func (a *App) ExportCSV() (string, error) {
	return a.saveExport("貸出記録を保存", "貸出記録", csvFile, (*store.Store).WriteCSV)
}

// ExportCodeCSV saves the list of tool codes. It returns "" when cancelled.
func (a *App) ExportCodeCSV() (string, error) {
	return a.saveExport("工具コードを保存", "工具コード", csvFile, (*store.Store).WriteCodeCSV)
}

// ExportCodeExcel saves the list of tool codes with their barcodes. It returns
// "" when cancelled.
func (a *App) ExportCodeExcel() (string, error) {
	return a.saveExport("バーコード付きの一覧を保存", "工具コード", excelFile, (*store.Store).WriteCodeExcel)
}

// ExportCodeExcelOf saves the same data for the chosen units only, from the new
// tool screen and the tool list. It returns "" when cancelled.
func (a *App) ExportCodeExcelOf(codes []string) (string, error) {
	data, err := staff(a, func() ([]byte, error) {
		var buf bytes.Buffer
		err := a.st.WriteCodeExcelOf(&buf, codes)
		return buf.Bytes(), err
	})
	if err != nil {
		return "", err
	}
	return a.saveAs("テプラ用のExcelを保存", "工具コード_選んだ分", excelFile, data)
}

var (
	csvFile   = runtime.FileFilter{DisplayName: "CSV", Pattern: "*.csv"}
	excelFile = runtime.FileFilter{DisplayName: "Excel", Pattern: "*.xlsx"}
)

// saveExport saves what write produces to a file the admin chooses.
func (a *App) saveExport(title, name string, kind runtime.FileFilter, write func(*store.Store, io.Writer) error) (string, error) {
	data, err := admin(a, func() ([]byte, error) {
		var buf bytes.Buffer
		err := write(a.st, &buf)
		return buf.Bytes(), err
	})
	if err != nil {
		return "", err
	}
	return a.saveAs(title, name, kind, data)
}

// saveAs asks where to put a file, named with today's date unless changed.
func (a *App) saveAs(title, name string, kind runtime.FileFilter, data []byte) (string, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           title,
		DefaultFilename: name + "_" + time.Now().Format("20060102") + strings.TrimPrefix(kind.Pattern, "*"),
		Filters:         []runtime.FileFilter{kind},
	})
	if err != nil || path == "" {
		return "", err
	}
	return path, os.WriteFile(path, data, 0o600)
}

// PublishNow updates the web page without waiting for the next half hour.
func (a *App) PublishNow() (bool, error) {
	return admin(a, func() (bool, error) { return a.pub.Publish() })
}

// OpenWebPage shows the public page in the browser.
func (a *App) OpenWebPage() error {
	return a.adminDo(func() error {
		if a.webURL == "" {
			return errors.New(a.webError)
		}
		runtime.BrowserOpenURL(a.ctx, a.webURL)
		return nil
	})
}
