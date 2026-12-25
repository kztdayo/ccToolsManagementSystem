package app

// Days on which the Creation Center is closed, or given over to study, do not
// count towards a return date. They are read from the calendars that the
// university's page shows, and never written to.

import (
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"cctools/internal/due"
	"cctools/internal/gcal"
	"cctools/internal/store"
)

const (
	settingCalendarPage  = "calendar_page"
	settingCalendarWords = "calendar_words"
	settingCalendarRead  = "calendar_read_at"
	settingCalendarHours = "calendar_hours"

	defaultCalendarPage = "https://www.osaka-sandai.ac.jp/campuslife/creation_center/ev_schedule.html"
	// An event counts if its title has one of these. The calendar writes the
	// study room's opening both ways, 開放 and 解放.
	defaultCalendarWords = "休館、自習室開放、自習室解放"

	defaultCalendarHours = 3
	maxCalendarHours     = 24
	calendarRetry        = 5 * time.Minute // after a failure
)

// CalendarStatus is what the settings screen shows about the calendar.
type CalendarStatus struct {
	Page    string `json:"page"`
	Words   string `json:"words"`
	Hours   int    `json:"hours"` // between one reading and the next
	ReadAt  string `json:"readAt"`
	Warning string `json:"warning"`
}

type calendarReading struct {
	days    []store.CalendarDay
	skipped []string // repeated events of which only the first day is counted
}

// calendarSettings returns the page and the words in use. Call it with mu held.
func (a *App) calendarSettings() (page, words string, err error) {
	if page, err = a.st.Setting(settingCalendarPage); err != nil {
		return "", "", err
	}
	if page == "" {
		page = defaultCalendarPage
	}
	words, err = a.st.Setting(settingCalendarWords)
	if words == "" {
		words = defaultCalendarWords
	}
	return page, words, err
}

func (a *App) calendarStatus() (CalendarStatus, error) {
	page, words, err := a.calendarSettings()
	if err != nil {
		return CalendarStatus{}, err
	}
	hours, err := a.calendarHours()
	if err != nil {
		return CalendarStatus{}, err
	}
	readAt, err := a.st.Setting(settingCalendarRead)
	return CalendarStatus{Page: page, Words: words, Hours: hours, ReadAt: readAt, Warning: a.calendarWarning}, err
}

// calendarHours is how often the calendars are read. Call it with mu held.
func (a *App) calendarHours() (int, error) {
	v, err := a.st.Setting(settingCalendarHours)
	if n, bad := strconv.Atoi(v); bad == nil && n >= 1 && n <= maxCalendarHours {
		return n, err
	}
	return defaultCalendarHours, err
}

// readCalendar reads every calendar the page shows. It fails if any of them
// does, as half a reading would drop days. It waits for the network: call it
// without mu held.
func (a *App) readCalendar(page, words string) (calendarReading, error) {
	client := a.calendarClient
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	var r calendarReading
	shown, err := gcal.Fetch(client, page)
	if err != nil {
		return r, err
	}
	calendars := gcal.Embedded(shown)
	if len(calendars) == 0 {
		return r, errors.New("ページにGoogleカレンダーが見つかりません")
	}

	list := strings.FieldsFunc(words, func(c rune) bool { return strings.ContainsRune("、,，\n", c) })
	for i := range list {
		list[i] = strings.TrimSpace(list[i])
	}
	until := time.Now().AddDate(2, 0, 0)
	names := map[string]string{} // by date
	for i, address := range calendars {
		data, err := gcal.Fetch(client, address)
		var days []gcal.Day
		var skipped []string
		if err == nil {
			days, skipped, err = gcal.Days(data, list, until)
		}
		if err != nil {
			return r, fmt.Errorf("%d番目のカレンダー: %w", i+1, err)
		}
		for _, d := range days {
			if _, ok := names[d.Date]; !ok {
				names[d.Date] = d.Name
			}
		}
		r.skipped = append(r.skipped, skipped...)
	}
	for _, date := range slices.Sorted(maps.Keys(names)) {
		r.days = append(r.days, store.CalendarDay{Date: date, Name: names[date]})
	}
	slices.Sort(r.skipped)
	r.skipped = slices.Compact(r.skipped)
	return r, nil
}

// useCalendar keeps what was read and returns how many days from today on it
// holds. Call it with mu held.
func (a *App) useCalendar(r calendarReading) (int, error) {
	changed, err := a.st.SetCalendarDays(r.days)
	if err != nil {
		return 0, err
	}
	if err := a.st.SetSetting(settingCalendarRead, time.Now().Format(time.RFC3339)); err != nil {
		return 0, err
	}
	a.calendarWarning = ""
	if len(r.skipped) > 0 {
		a.calendarWarning = "大学のカレンダーの繰り返し予定のうち、対応していない形のものは最初の日だけを数えません: " +
			strings.Join(r.skipped, "、")
		log.Print(a.calendarWarning)
	}
	if changed && a.ctx != nil { // tests have no window to tell
		a.changed()
	}
	upcoming, today := 0, time.Now().Format(due.DateKey)
	for _, d := range r.days {
		if d.Date >= today {
			upcoming++
		}
	}
	return upcoming, nil
}

// refreshCalendar reads the calendars again. While they cannot be read, what
// was read last stays in use.
func (a *App) refreshCalendar() error {
	a.mu.Lock()
	if a.st == nil {
		a.mu.Unlock()
		return nil
	}
	page, words, err := a.calendarSettings()
	a.mu.Unlock()
	if err != nil {
		return err
	}

	read, err := a.readCalendar(page, words)

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.st == nil {
		return nil
	}
	// The settings may have been changed while waiting.
	nowPage, nowWords, settingsErr := a.calendarSettings()
	if settingsErr != nil || nowPage != page || nowWords != words {
		return settingsErr
	}
	if err == nil {
		_, err = a.useCalendar(read)
	}
	if err != nil {
		a.calendarWarning = "大学のページから休館日を読み込めていません（前回読み込んだ内容を使います）: " + err.Error()
		log.Print(a.calendarWarning)
	}
	return err
}

// calendarWait is how long after a reading the next one is due.
func (a *App) calendarWait(failed bool) time.Duration {
	if failed {
		return calendarRetry
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	hours := defaultCalendarHours
	if a.st != nil {
		if n, err := a.calendarHours(); err == nil {
			hours = n
		}
	}
	return time.Duration(hours) * time.Hour
}

// runCalendar reads the calendars at start-up and then at the interval set,
// sooner after a failure. It runs apart from the other jobs, which must not
// wait for it.
func (a *App) runCalendar() {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	var last time.Time
	failed := false
	for {
		// Wall-clock time, so that a sleeping PC catches up when it wakes. The
		// interval is looked up each time, so that a change to it counts at once.
		if now := time.Now().Round(0); now.Sub(last) >= a.calendarWait(failed) {
			failed = a.refreshCalendar() != nil
			last = now
		}
		select {
		case <-a.stop:
			return
		case <-tick.C:
		}
	}
}

// SaveCalendar stores the page to read, the words that mark the days and the
// hours between readings, once a reading with them has worked. Empty or 0 means
// the usual one. It returns the number of days from today on that now do not
// count.
func (a *App) SaveCalendar(page, words string, hours int) (int, error) {
	if err := a.isAdmin(); err != nil {
		return 0, err
	}
	if page = strings.TrimSpace(page); page == "" {
		page = defaultCalendarPage
	}
	page, err := gcal.Address(page)
	if err != nil {
		return 0, err
	}
	if words = strings.TrimSpace(words); words == "" {
		words = defaultCalendarWords
	}
	if hours == 0 {
		hours = defaultCalendarHours
	}
	if hours < 1 || hours > maxCalendarHours {
		return 0, fmt.Errorf("更新の間隔は1〜%d時間で指定してください", maxCalendarHours)
	}
	read, err := a.readCalendar(page, words)
	if err != nil {
		return 0, err
	}
	return admin(a, func() (int, error) {
		// The usual ones are not stored, so that a later version can change them.
		for key, v := range map[string][2]string{
			settingCalendarPage:  {page, defaultCalendarPage},
			settingCalendarWords: {words, defaultCalendarWords},
			settingCalendarHours: {strconv.Itoa(hours), strconv.Itoa(defaultCalendarHours)},
		} {
			value := v[0]
			if value == v[1] {
				value = ""
			}
			if err := a.st.SetSetting(key, value); err != nil {
				return 0, err
			}
		}
		return a.useCalendar(read)
	})
}

// ReadCalendarNow reads the calendars without waiting for the next hour.
func (a *App) ReadCalendarNow() (int, error) {
	status, err := admin(a, a.calendarStatus)
	if err != nil {
		return 0, err
	}
	return a.SaveCalendar(status.Page, status.Words, status.Hours)
}
