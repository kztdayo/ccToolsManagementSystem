// Package gcal reads the public Google calendars that a web page shows, in the
// iCalendar form Google serves them in. It only reads.
package gcal

import (
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // a PC without Go has no time zone database of its own
)

const maxSize = 10 << 20

var errNotCalendar = errors.New("カレンダーのデータを読み取れません")

// Day is a date on which a matching event takes place.
type Day struct {
	Date string // 2006-01-02
	Name string // the title of the event
}

var embeds = regexp.MustCompile(`https://calendar\.google\.com/calendar/embed\?[^"'<>\s]+`)

// Embedded returns the iCalendar addresses of the calendars a page shows in
// Google's embedded view. They can be read if the calendars are public.
func Embedded(page []byte) []string {
	var found []string
	for _, embed := range embeds.FindAll(page, -1) {
		u, err := url.Parse(html.UnescapeString(string(embed)))
		if err != nil {
			continue
		}
		for _, src := range u.Query()["src"] {
			// Google writes a calendar's ID as it is or in base64.
			id := src
			if !strings.Contains(id, "@") {
				b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.ReplaceAll(src, " ", "+"), "="))
				if err != nil || !strings.Contains(string(b), "@") {
					continue
				}
				id = string(b)
			}
			address := "https://calendar.google.com/calendar/ical/" + url.PathEscape(id) + "/public/basic.ics"
			if !slices.Contains(found, address) {
				found = append(found, address)
			}
		}
	}
	return found
}

// Address tidies what was typed in as the address of the page.
func Address(text string) (string, error) {
	text = strings.TrimSpace(text)
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", errors.New("https:// で始まるページのURLを入力してください")
	}
	return text, nil
}

// Fetch downloads a page or a calendar. Its errors are shown on the screen, so
// they leave out the long address.
func Fetch(client *http.Client, address string) ([]byte, error) {
	resp, err := client.Get(address)
	if err != nil {
		var withAddress *url.Error
		if errors.As(err, &withAddress) {
			err = withAddress.Err
		}
		return nil, fmt.Errorf("接続できません: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("読み込めません（%s）。URLを確かめてください", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, fmt.Errorf("読み込みが途中で切れました: %w", err)
	}
	if len(data) > maxSize {
		return nil, errors.New("読み込む内容が大きすぎます")
	}
	return data, nil
}

// Days returns, in order, the dates up to until on which an event takes place
// whose title has one of the words in it. Dates are those of until's time zone.
// skipped names the matching events that repeat in a way not understood here:
// only their first time is counted.
func Days(data []byte, words []string, until time.Time) (days []Day, skipped []string, err error) {
	events, err := parse(data)
	if err != nil {
		return nil, nil, err
	}
	here := until.Location()
	last := until.Format("2006-01-02")

	// One time of a repeated event that was changed comes as an event of its
	// own, which names the time it replaces.
	replaced := map[string]map[int64]bool{}
	for _, e := range events {
		if t, _, err := moment(e.first("RECURRENCE-ID"), here); err == nil {
			uid := e.first("UID").value
			if replaced[uid] == nil {
				replaced[uid] = map[int64]bool{}
			}
			replaced[uid][t.Unix()] = true
		}
	}

	found := map[string]string{}
	for _, e := range events {
		title := unescape.Replace(e.first("SUMMARY").value)
		if e.first("STATUS").value == "CANCELLED" || !slices.ContainsFunc(words, func(w string) bool {
			return w != "" && strings.Contains(title, w)
		}) {
			continue
		}
		start, allDay, err := moment(e.first("DTSTART"), here)
		if err != nil {
			continue
		}
		end, _, err := moment(e.first("DTEND"), here)
		if err != nil {
			end = start
		}

		starts := []time.Time{start}
		if value := e.first("RRULE").value; value != "" && e.first("RECURRENCE-ID").value == "" {
			if r, ok := parseRule(value, here); ok {
				out := maps.Clone(replaced[e.first("UID").value])
				if out == nil {
					out = map[int64]bool{}
				}
				for _, p := range e["EXDATE"] {
					for _, v := range strings.Split(p.value, ",") {
						if t, _, err := moment(property{p.params, v}, here); err == nil {
							out[t.Unix()] = true
						}
					}
				}
				starts = slices.DeleteFunc(r.starts(start, until), func(t time.Time) bool { return out[t.Unix()] })
			} else {
				skipped = append(skipped, title)
			}
		}

		for _, t := range starts {
			finish := t.Add(end.Sub(start))
			if allDay { // whole days, whatever the clocks do in between
				finish = t.AddDate(0, 0, int(end.Sub(start).Round(24*time.Hour)/(24*time.Hour)))
			}
			// The end is the first moment the event is over.
			final := t
			if finish.After(t) {
				final = finish.Add(-time.Second)
			}
			to := final.In(here).Format("2006-01-02")
			for d := t.In(here); ; d = d.AddDate(0, 0, 1) {
				date := d.Format("2006-01-02")
				if date > to || date > last {
					break
				}
				if _, ok := found[date]; !ok {
					found[date] = title
				}
			}
		}
	}

	for _, date := range slices.Sorted(maps.Keys(found)) {
		days = append(days, Day{date, found[date]})
	}
	return days, skipped, nil
}

type property struct {
	params map[string]string
	value  string
}

// event is the properties of one VEVENT by name.
type event map[string][]property

func (e event) first(name string) property {
	if p := e[name]; len(p) > 0 {
		return p[0]
	}
	return property{}
}

var unescape = strings.NewReplacer(`\\`, `\`, `\;`, `;`, `\,`, `,`, `\n`, " ", `\N`, " ")

func parse(data []byte) ([]event, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	// A long line goes on after a line break and a space.
	text = strings.NewReplacer("\n ", "", "\n\t", "").Replace(text)
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if !strings.HasPrefix(text, "BEGIN:VCALENDAR") || !strings.HasSuffix(text, "END:VCALENDAR") {
		return nil, errNotCalendar
	}

	var events []event
	var current event
	inner := 0 // parts inside the event, such as alarms, have their own titles
	for _, line := range strings.Split(text, "\n") {
		name, p := split(line)
		switch {
		case name == "BEGIN" && p.value == "VEVENT":
			current, inner = event{}, 0
		case current == nil:
		case name == "END" && p.value == "VEVENT":
			events = append(events, current)
			current = nil
		case name == "BEGIN":
			inner++
		case name == "END":
			inner--
		case inner == 0:
			current[name] = append(current[name], p)
		}
	}
	return events, nil
}

// split reads a line of the form NAME;KEY=value;KEY="a:b":VALUE.
func split(line string) (string, property) {
	quoted := false
	for i, c := range line {
		if c == '"' {
			quoted = !quoted
		}
		if c != ':' || quoted {
			continue
		}
		parts := strings.Split(line[:i], ";")
		p := property{params: map[string]string{}, value: line[i+1:]}
		for _, part := range parts[1:] {
			k, v, _ := strings.Cut(part, "=")
			p.params[strings.ToUpper(k)] = strings.Trim(v, `"`)
		}
		return strings.ToUpper(parts[0]), p
	}
	return "", property{}
}

// moment reads a date or a time. A date starts here, and so does a time that
// names no zone.
func moment(p property, here *time.Location) (t time.Time, allDay bool, err error) {
	switch {
	case len(p.value) == 8:
		t, err = time.ParseInLocation("20060102", p.value, here)
		return t, true, err
	case strings.HasSuffix(p.value, "Z"):
		t, err = time.Parse("20060102T150405Z", p.value)
		return t, false, err
	}
	zone := here
	if id := p.params["TZID"]; id != "" {
		if z, err := time.LoadLocation(id); err == nil {
			zone = z
		}
	}
	t, err = time.ParseInLocation("20060102T150405", p.value, zone)
	return t, false, err
}

type weekday struct {
	n   int // the nth of the month, from the end if negative, or 0 for every one
	day time.Weekday
}

// rule is the part of RRULE that Google Calendar's own settings produce.
type rule struct {
	freq      string
	interval  int
	count     int       // 0: no limit
	end       time.Time // zero: no end
	days      []weekday
	monthDays []int // negative: from the end of the month
	months    []int
	weekStart time.Weekday
}

var weekdays = map[string]time.Weekday{
	"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday,
	"TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday,
}

// parseRule returns false for a rule with a part that is not understood.
func parseRule(value string, here *time.Location) (rule, bool) {
	r := rule{interval: 1, weekStart: time.Monday}
	ok := true
	number := func(s string) int {
		n, err := strconv.Atoi(s)
		ok = ok && err == nil
		return n
	}
	numbers := func(s string) (list []int) {
		for _, v := range strings.Split(s, ",") {
			list = append(list, number(v))
		}
		return list
	}
	for _, part := range strings.Split(value, ";") {
		k, v, _ := strings.Cut(part, "=")
		switch k {
		case "FREQ":
			r.freq = v
		case "INTERVAL":
			r.interval = number(v)
		case "COUNT":
			r.count = number(v)
		case "UNTIL":
			end, date, err := moment(property{value: v}, here)
			if date { // the whole of that day
				end = end.AddDate(0, 0, 1).Add(-time.Second)
			}
			r.end, ok = end, ok && err == nil
		case "BYDAY":
			for _, d := range strings.Split(v, ",") {
				if len(d) < 2 {
					return r, false
				}
				w := weekday{}
				if n := d[:len(d)-2]; n != "" {
					w.n = number(n)
				}
				day, known := weekdays[d[len(d)-2:]]
				w.day, ok = day, ok && known
				r.days = append(r.days, w)
			}
		case "BYMONTHDAY":
			r.monthDays = numbers(v)
		case "BYMONTH":
			r.months = numbers(v)
		case "WKST":
			day, known := weekdays[v]
			r.weekStart, ok = day, ok && known
		default:
			return r, false
		}
	}
	// "The nth weekday" is only understood within a month.
	nth := slices.ContainsFunc(r.days, func(w weekday) bool { return w.n != 0 })
	switch r.freq {
	case "DAILY", "WEEKLY":
		ok = ok && !nth
	case "MONTHLY":
	case "YEARLY":
		ok = ok && (!nth || r.months != nil)
	default:
		ok = false
	}
	return r, ok && r.interval > 0
}

// starts lists when the event that first starts at first takes place, up to
// until.
func (r rule) starts(first, until time.Time) []time.Time {
	date := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	s := date(first)
	limit := date(until).AddDate(0, 0, 1) // another zone may be a day ahead

	var out []time.Time
	for d := s; !d.After(limit) && (r.count == 0 || len(out) < r.count); d = d.AddDate(0, 0, 1) {
		if !d.Equal(s) && !r.matches(s, d) {
			continue
		}
		t := time.Date(d.Year(), d.Month(), d.Day(), first.Hour(), first.Minute(), first.Second(), 0, first.Location())
		if !r.end.IsZero() && t.After(r.end) {
			break
		}
		out = append(out, t)
	}
	return out
}

// matches reports whether the rule names the date d, for a first time on s.
func (r rule) matches(s, d time.Time) bool {
	if r.months != nil && !slices.Contains(r.months, int(d.Month())) {
		return false
	}
	switch r.freq {
	case "DAILY":
		return daysBetween(s, d)%r.interval == 0 && r.onMonthDay(d) && r.onWeekday(d)
	case "WEEKLY":
		weekOf := func(t time.Time) time.Time { return t.AddDate(0, 0, -((int(t.Weekday()) - int(r.weekStart) + 7) % 7)) }
		if daysBetween(weekOf(s), weekOf(d))/7%r.interval != 0 {
			return false
		}
		if r.days == nil {
			return d.Weekday() == s.Weekday()
		}
		return r.onWeekday(d)
	case "MONTHLY":
		months := (d.Year()-s.Year())*12 + int(d.Month()) - int(s.Month())
		return months%r.interval == 0 && r.onDayOfMonth(s, d)
	default: // YEARLY
		return (d.Year()-s.Year())%r.interval == 0 && (r.months != nil || d.Month() == s.Month()) && r.onDayOfMonth(s, d)
	}
}

func daysBetween(from, to time.Time) int { return int(to.Sub(from) / (24 * time.Hour)) }

// onDayOfMonth is for monthly and yearly rules: the named days, or else the day
// of the first time.
func (r rule) onDayOfMonth(s, d time.Time) bool {
	if r.days == nil && r.monthDays == nil {
		return d.Day() == s.Day()
	}
	return r.onMonthDay(d) && r.onWeekday(d)
}

func lastDay(d time.Time) int { return time.Date(d.Year(), d.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day() }

func (r rule) onMonthDay(d time.Time) bool {
	return r.monthDays == nil || slices.ContainsFunc(r.monthDays, func(n int) bool {
		return n == d.Day() || n == d.Day()-lastDay(d)-1
	})
}

func (r rule) onWeekday(d time.Time) bool {
	return r.days == nil || slices.ContainsFunc(r.days, func(w weekday) bool {
		switch {
		case w.day != d.Weekday():
			return false
		case w.n > 0:
			return (d.Day()-1)/7+1 == w.n
		case w.n < 0:
			return (lastDay(d)-d.Day())/7+1 == -w.n
		}
		return true
	})
}
