package app

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"cctools/internal/auth"
	"cctools/internal/reminder"
	"cctools/internal/store"
	"cctools/internal/userdb"
	"cctools/internal/web"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	defaultWebAddr = "127.0.0.1:8787"
	settingPIN     = "pin"
	settingUserDB  = "user_db"
)

var (
	errLocked   = errors.New("パスワードを入力してください")
	errNotAdmin = errors.New("管理画面を開き直してください")
	errBadPIN   = errors.New("パスワードが違います")
)

// App holds what the screens can call.
type App struct {
	ctx     context.Context
	dataDir string
	st      *store.Store
	pub     *web.Publisher
	server  *http.Server
	stop    chan struct{}

	// mu serialises scans and jobs, and guards the fields below.
	mu          sync.Mutex
	unlocked    bool
	admin       bool
	undoLoan    int64
	undoStatus  string
	sending     bool             // reminder mails are on their way
	mailApp     reminder.MailApp // nil means Outlook; tests have their own
	webURL      string
	webError    string
	startError  string
	backupError string
	// picturesBackedUp is the database copy whose pictures are done too.
	picturesBackedUp string
	openedWeb        bool
	calendarWarning  string
	calendarClient   *http.Client // nil means the usual one; tests have their own
	photoSource      string       // center_photos of the source; "" where there is none
}

// State tells the screen what to show first.
type State struct {
	HasPIN   bool   `json:"hasPin"`
	Unlocked bool   `json:"unlocked"`
	Admin    bool   `json:"admin"`
	WebURL   string `json:"webUrl"`
	Error    string `json:"error"`
}

func dataDir() (string, error) {
	if dir := os.Getenv("CCTOOLS_DATA_DIR"); dir != "" {
		return filepath.Abs(dir)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ccTools"), nil
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.mu.Lock()
	defer a.mu.Unlock()

	dir, err := dataDir()
	if err == nil {
		a.dataDir = dir
		a.st, err = store.Open(filepath.Join(dir, "cctools.db"))
	}
	if err == nil {
		err = a.useUserDB()
	}
	if err == nil {
		err = a.photos().Make()
	}
	if err != nil {
		a.startError = "データを開けません: " + err.Error()
		log.Print(a.startError)
		return
	}
	a.photoSource = sourcePhotos()
	// Lending works without the list; the screens say so at the next change.
	if err := a.saveList(); err != nil {
		log.Print(err)
	}
	a.pub = &web.Publisher{Dir: filepath.Join(dir, "web"), Fetch: a.st.PublicStatus, Now: time.Now}
	a.startWeb()
	a.stop = make(chan struct{})
	// Checks and publishing run even before the password is entered.
	go a.runScheduler()
	go a.runCalendar()
}

// userDB is ccgateman's database, as set on the settings screen or else by the
// environment.
func (a *App) userDB() (userdb.File, error) {
	v, err := a.st.Setting(settingUserDB)
	return userdb.Locate(v, os.Getenv), err
}

// useUserDB makes lending look borrowers up in that database.
func (a *App) useUserDB() error {
	f, err := a.userDB()
	if err == nil {
		a.st.Directory = f
	}
	return err
}

// startWeb serves the public page to this PC only. Lending works without it.
func (a *App) startWeb() {
	addr := os.Getenv("CCTOOLS_WEB_ADDR")
	if addr == "" {
		addr = defaultWebAddr
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		a.webError = "Webページを開始できません: " + err.Error()
		log.Print(a.webError)
		return
	}
	a.webURL = "http://" + listener.Addr().String() + "/"
	a.server = &http.Server{Handler: web.Handler(a.pub.Dir), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := a.server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			log.Print(err)
		}
	}()
	log.Print("Webページ: " + a.webURL)
}

func (a *App) domReady(ctx context.Context) {
	protectWindow() // or a file dialog can close the program
	a.mu.Lock()
	defer a.mu.Unlock()
	if os.Getenv("CCTOOLS_OPEN_WEB") == "1" && a.webURL != "" && !a.openedWeb {
		a.openedWeb = true
		runtime.BrowserOpenURL(ctx, a.webURL)
	}
}

func (a *App) shutdown(context.Context) {
	if a.stop != nil {
		close(a.stop)
	}
	if a.server != nil {
		a.server.Close()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.st != nil {
		a.st.Close()
		a.st = nil
	}
}

// ready, kiosk and manage guard the bound methods. Call them with mu held.
func (a *App) ready() error {
	if a.st == nil {
		return errors.New(a.startError)
	}
	return nil
}

func (a *App) kiosk() error {
	if err := a.ready(); err != nil {
		return err
	}
	if !a.unlocked {
		return errLocked
	}
	return nil
}

func (a *App) manage() error {
	if err := a.kiosk(); err != nil {
		return err
	}
	if !a.admin {
		return errNotAdmin
	}
	return nil
}

// State reports the lock state.
func (a *App) State() (State, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := State{Unlocked: a.unlocked, Admin: a.admin, WebURL: a.webURL, Error: a.startError}
	if a.st == nil {
		return s, nil
	}
	hash, err := a.st.Setting(settingPIN)
	s.HasPIN = hash != ""
	return s, err
}

func (a *App) savePIN(pin string) error {
	if !auth.ValidPIN(pin) {
		return errors.New("パスワードは数字4桁にしてください")
	}
	hash, err := auth.HashPIN(pin)
	if err != nil {
		return err
	}
	return a.st.SetSetting(settingPIN, hash)
}

func (a *App) checkPIN(pin string) error {
	hash, err := a.st.Setting(settingPIN)
	if err != nil {
		return err
	}
	if !auth.VerifyPIN(pin, hash) {
		time.Sleep(time.Second) // slows down guessing
		return errBadPIN
	}
	return nil
}

// SetupPIN sets the password on the very first start.
func (a *App) SetupPIN(pin string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return err
	}
	hash, err := a.st.Setting(settingPIN)
	if err != nil {
		return err
	}
	if hash != "" {
		return errors.New("パスワードは設定済みです")
	}
	if err := a.savePIN(pin); err != nil {
		return err
	}
	a.unlocked = true
	return nil
}

// Unlock opens the lending screen.
func (a *App) Unlock(pin string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return err
	}
	if err := a.checkPIN(pin); err != nil {
		return err
	}
	a.unlocked = true
	return nil
}

// OpenAdmin asks for the password again, for the loan list and the admin screen.
func (a *App) OpenAdmin(pin string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.kiosk(); err != nil {
		return err
	}
	if err := a.checkPIN(pin); err != nil {
		return err
	}
	a.admin = true
	return nil
}

// CloseAdmin locks the admin screens again.
func (a *App) CloseAdmin() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.admin = false
}

// ChangePIN sets a new password from the admin screen.
func (a *App) ChangePIN(pin string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.manage(); err != nil {
		return err
	}
	return a.savePIN(pin)
}

// changed tells the screens to reload.
func (a *App) changed() { runtime.EventsEmit(a.ctx, "data-changed") }
