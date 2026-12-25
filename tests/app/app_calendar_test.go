package app_test

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	. "cctools/internal/app"
)

const (
	universityPage = "https://www.osaka-sandai.ac.jp/campuslife/creation_center/ev_schedule.html"
	pagePath       = "/campuslife/creation_center/ev_schedule.html"
	newsPath       = "/calendar/ical/news@group.calendar.google.com/public/basic.ics"
	workshopPath   = "/calendar/ical/workshop@group.calendar.google.com/public/basic.ics"
)

var tomorrow = time.Now().AddDate(0, 0, 1)

// web stands in for the university's page and for Google: the page shows two
// calendars, each with one all-day event.
type web struct {
	mu     sync.Mutex
	titles map[string]string // by calendar path: the event tomorrow
	broken string            // a path that fails
	during func()            // runs while the app is waiting for the page
}

func (w *web) set(change func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	change()
}

// toServer sends every request to the test server, keeping its path.
type toServer struct{ server *httptest.Server }

func (t toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	u, err := url.Parse(t.server.URL)
	if err != nil {
		return nil, err
	}
	sent := r.Clone(r.Context())
	sent.URL.Scheme, sent.URL.Host = u.Scheme, u.Host
	return t.server.Client().Transport.RoundTrip(sent)
}

func serveWeb(t *testing.T, a *App) *web {
	t.Helper()
	s := &web{titles: map[string]string{newsPath: "休館", workshopPath: "安全講習"}}
	id := func(name string) string {
		return base64.RawStdEncoding.EncodeToString([]byte(name + "@group.calendar.google.com"))
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		title, known := s.titles[r.URL.Path]
		broken, during := s.broken == r.URL.Path, s.during
		s.mu.Unlock()
		switch {
		case broken:
			w.WriteHeader(http.StatusInternalServerError)
		case r.URL.Path == pagePath:
			if during != nil {
				during()
			}
			w.Write([]byte(`<iframe src="https://calendar.google.com/calendar/embed?src=` + id("news") + "&#038;src=" + id("workshop") + `"></iframe>`))
		case known:
			w.Write([]byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nSUMMARY:" + title +
				"\r\nDTSTART;VALUE=DATE:" + tomorrow.Format("20060102") + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
		case r.URL.Path == "/empty.html":
			w.Write([]byte("<p>準備中です</p>"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	SetCalendarClientForTest(a, &http.Client{Transport: toServer{server}})
	return s
}

// calendarNames are the titles the holiday screen shows for tomorrow.
func calendarNames(t *testing.T, a *App) string {
	t.Helper()
	m, err := a.HolidayMonth(tomorrow.Format("2006-01"))
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, d := range m.Calendar {
		names = append(names, d.Name)
	}
	return strings.Join(names, " ")
}

func calendarStatus(t *testing.T, a *App) CalendarStatus {
	t.Helper()
	s, err := a.Settings()
	if err != nil {
		t.Fatal(err)
	}
	return s.Calendar
}

func TestTheUniversityCalendarIsReadWithoutSetup(t *testing.T) {
	a := adminApp(t)
	serveWeb(t, a)
	if got := calendarStatus(t, a); got.Page != universityPage || got.Words != "休館、自習室開放、自習室解放" || got.ReadAt != "" {
		t.Fatalf("before: %+v", got)
	}

	if err := RefreshCalendarForTest(a); err != nil {
		t.Fatal(err)
	}
	if got := calendarNames(t, a); got != "休館" {
		t.Errorf("tomorrow = %q", got)
	}
	if got := calendarStatus(t, a); got.ReadAt == "" || got.Warning != "" {
		t.Errorf("after: %+v", got)
	}
}

func TestEveryCalendarOnThePageCounts(t *testing.T) {
	a := adminApp(t)
	s := serveWeb(t, a)
	s.set(func() { s.titles = map[string]string{newsPath: "開館日", workshopPath: "自習室開放"} })
	if n, err := a.ReadCalendarNow(); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if got := calendarNames(t, a); got != "自習室開放" {
		t.Errorf("tomorrow = %q", got)
	}
}

func TestOnlyTheAdminScreenSetsTheCalendar(t *testing.T) {
	a := adminApp(t)
	serveWeb(t, a)
	SetAdminForTest(a, false)
	for name, run := range map[string]func() error{
		"save": func() error { _, err := a.SaveCalendar(universityPage, "", 0); return err },
		"read": func() error { _, err := a.ReadCalendarNow(); return err },
	} {
		if err := run(); err != ErrNotAdminForTest {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAPageWithoutACalendarIsNotKept(t *testing.T) {
	a := adminApp(t)
	serveWeb(t, a)
	for _, page := range []string{
		"https://www.osaka-sandai.ac.jp/empty.html",
		"https://www.osaka-sandai.ac.jp/moved.html",
		"http://www.osaka-sandai.ac.jp" + pagePath,
	} {
		if _, err := a.SaveCalendar(page, "", 0); err == nil {
			t.Errorf("%s accepted", page)
		}
	}
	if got := calendarStatus(t, a); got.Page != universityPage {
		t.Errorf("page = %q", got.Page)
	}
}

func TestTheWordsCanBeChanged(t *testing.T) {
	a := adminApp(t)
	serveWeb(t, a)
	if n, err := a.SaveCalendar("", "棚卸し, 講習", 0); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if got := calendarNames(t, a); got != "安全講習" {
		t.Errorf("tomorrow = %q", got)
	}
	if got := calendarStatus(t, a); got.Words != "棚卸し, 講習" || got.Page != universityPage {
		t.Errorf("%+v", got)
	}
}

func TestTheCalendarIsReadEveryThreeHoursUnlessChanged(t *testing.T) {
	a := adminApp(t)
	serveWeb(t, a)
	check := func(hours int) {
		t.Helper()
		if got := calendarStatus(t, a).Hours; got != hours {
			t.Errorf("hours = %d, want %d", got, hours)
		}
		if got, want := CalendarWaitForTest(a, false), time.Duration(hours)*time.Hour; got != want {
			t.Errorf("wait = %v, want %v", got, want)
		}
	}
	check(3)

	if _, err := a.SaveCalendar("", "", 12); err != nil {
		t.Fatal(err)
	}
	check(12)
	// After a failure it does not wait for the next turn.
	if got := CalendarWaitForTest(a, true); got != 5*time.Minute {
		t.Errorf("wait after a failure = %v", got)
	}

	for _, hours := range []int{-1, 25} {
		if _, err := a.SaveCalendar("", "", hours); err == nil {
			t.Errorf("%d hours accepted", hours)
		}
	}
	check(12)

	if _, err := a.SaveCalendar("", "", 0); err != nil {
		t.Fatal(err)
	}
	check(3)
}

// The university's calendar already says which days are closed, so staff have
// nothing to register for a month it covers.
func TestAMonthInTheUniversityCalendarNeedsNoRegistering(t *testing.T) {
	a := adminApp(t)
	serveWeb(t, a)
	month := tomorrow.Format("2006-01")
	missing := func() bool {
		t.Helper()
		board, err := a.CheckBoard()
		if err != nil {
			t.Fatal(err)
		}
		m, err := a.HolidayMonth(month)
		if err != nil {
			t.Fatal(err)
		}
		listed := slices.Contains(board.MissingMonths, month)
		if listed == m.Registered {
			t.Errorf("registered = %v, but missing = %q", m.Registered, board.MissingMonths)
		}
		return listed
	}

	if !missing() {
		t.Error("not missing before anything is read")
	}
	if err := RefreshCalendarForTest(a); err != nil {
		t.Fatal(err)
	}
	if missing() {
		t.Error("still missing")
	}
}

// Half a reading would drop the days of the calendar that failed.
func TestTheLastReadingIsKeptWhileAnyPartCannotBeRead(t *testing.T) {
	a := adminApp(t)
	s := serveWeb(t, a)
	if err := RefreshCalendarForTest(a); err != nil {
		t.Fatal(err)
	}

	s.set(func() { s.broken, s.titles[newsPath] = workshopPath, "開館日" })
	if err := RefreshCalendarForTest(a); err == nil {
		t.Fatal("no error")
	}
	if got := calendarNames(t, a); got != "休館" {
		t.Errorf("tomorrow = %q", got)
	}
	warning := calendarStatus(t, a).Warning
	board, err := a.CheckBoard()
	if err != nil || warning == "" || !strings.Contains(strings.Join(board.Warnings, "\n"), warning) {
		t.Errorf("warning %q, board %q, %v", warning, board.Warnings, err)
	}

	s.set(func() { s.broken = "" })
	if err := RefreshCalendarForTest(a); err != nil {
		t.Fatal(err)
	}
	if got, w := calendarNames(t, a), calendarStatus(t, a).Warning; got != "" || w != "" {
		t.Errorf("tomorrow = %q, warning = %q", got, w)
	}
}

// Lending must not wait for the network, and an answer for settings that have
// been changed meanwhile is thrown away.
func TestTheCalendarIsReadWithoutHoldingUpTheApp(t *testing.T) {
	a := adminApp(t)
	s := serveWeb(t, a)
	s.set(func() {
		s.during = func() {
			if _, err := a.HolidayMonth(tomorrow.Format("2006-01")); err != nil {
				t.Error(err)
			}
			if err := StoreForTest(a).SetSetting("calendar_words", "棚卸し"); err != nil {
				t.Error(err)
			}
		}
	})
	done := make(chan error, 1)
	go func() { done <- RefreshCalendarForTest(a) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the app was held while waiting")
	}
	if got := calendarNames(t, a); got != "" {
		t.Errorf("tomorrow = %q", got)
	}
}
