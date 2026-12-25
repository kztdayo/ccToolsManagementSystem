package gcal_test

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	. "cctools/internal/gcal"
)

var (
	tokyo = time.FixedZone("JST", 9*60*60)
	until = time.Date(2027, 12, 31, 0, 0, 0, 0, tokyo)
	words = []string{"休館", "自習室開放", "自習室解放"}
)

// calendar is a file as Google gives it, holding the events.
func calendar(events ...string) []byte {
	lines := "BEGIN:VCALENDAR\nVERSION:2.0\n" +
		// The time zone block has dates and a rule of its own, which are not events.
		"BEGIN:VTIMEZONE\nTZID:Asia/Tokyo\nBEGIN:STANDARD\nDTSTART:19700101T000000\nRRULE:FREQ=YEARLY\nSUMMARY:休館\nEND:STANDARD\nEND:VTIMEZONE\n"
	for _, e := range events {
		lines += "BEGIN:VEVENT\n" + strings.TrimSpace(e) + "\nEND:VEVENT\n"
	}
	return []byte(strings.ReplaceAll(lines+"END:VCALENDAR\n", "\n", "\r\n"))
}

// dates reads the calendar and returns the counted dates.
func dates(t *testing.T, events ...string) []string {
	t.Helper()
	days, skipped, err := Days(calendar(events...), words, until)
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 0 {
		t.Fatalf("skipped: %v", skipped)
	}
	got := []string{}
	for _, d := range days {
		got = append(got, d.Date)
	}
	return got
}

func want(t *testing.T, got []string, dates ...string) {
	t.Helper()
	if !slices.Equal(got, dates) {
		t.Errorf("got  %v\nwant %v", got, dates)
	}
}

func allDay(title, from, to string) string {
	return "SUMMARY:" + title + "\nDTSTART;VALUE=DATE:" + from + "\nDTEND;VALUE=DATE:" + to
}

func TestAnAllDayEventCountsEachDayBeforeItsEnd(t *testing.T) {
	want(t, dates(t, allDay("冬季休館", "20261229", "20270102")),
		"2026-12-29", "2026-12-30", "2026-12-31", "2027-01-01")
}

func TestOnlyTitlesWithOneOfTheWordsCount(t *testing.T) {
	want(t, dates(t,
		allDay("休館日", "20261201", "20261202"),
		allDay("自習室開放", "20261202", "20261203"),
		allDay("3号館 自習室解放（終日）", "20261203", "20261204"),
		allDay("会議", "20261204", "20261205"),
	), "2026-12-01", "2026-12-02", "2026-12-03")
}

func TestTheNameIsTheTitle(t *testing.T) {
	days, _, err := Days(calendar(allDay(`自習室開放\, 午後\; 3号館`, "20261202", "20261203")), words, until)
	if err != nil || len(days) != 1 || days[0].Name != "自習室開放, 午後; 3号館" {
		t.Fatal(days, err)
	}
}

func TestALongTitleGoesOnOnTheNextLine(t *testing.T) {
	want(t, dates(t, "SUMMARY:自習室\n 開放\nDTSTART;VALUE=DATE:20261202"), "2026-12-02")
}

func TestATimedEventCountsForItsDayHere(t *testing.T) {
	want(t, dates(t,
		// 23:00 UTC on the 24th is the morning of the 25th in Japan.
		"SUMMARY:休館\nDTSTART:20261224T230000Z\nDTEND:20261225T010000Z",
		// 20:00 on the 27th in New York is the 28th in Japan.
		"SUMMARY:休館\nDTSTART;TZID=America/New_York:20261227T200000\nDTEND;TZID=America/New_York:20261227T210000",
	), "2026-12-25", "2026-12-28")
}

func TestAnEventEndingAtMidnightDoesNotCountTheNextDay(t *testing.T) {
	want(t, dates(t, "SUMMARY:自習室開放\nDTSTART;TZID=Asia/Tokyo:20261225T180000\nDTEND;TZID=Asia/Tokyo:20261226T000000"),
		"2026-12-25")
}

func TestCancelledEventsAndRemindersInsideAnEventDoNotCount(t *testing.T) {
	want(t, dates(t,
		allDay("休館", "20261202", "20261203")+"\nSTATUS:CANCELLED",
		"SUMMARY:会議\nDTSTART;VALUE=DATE:20261203\nBEGIN:VALARM\nSUMMARY:休館\nEND:VALARM",
	))
}

func TestRepeatedEvents(t *testing.T) {
	// 2026-12-05 is a Saturday.
	for name, c := range map[string]struct {
		start, rule string
		dates       []string
	}{
		"weekly on named days":      {"20261205", "FREQ=WEEKLY;BYDAY=SA,TU;UNTIL=20261215", []string{"2026-12-05", "2026-12-08", "2026-12-12", "2026-12-15"}},
		"every other week":          {"20261205", "FREQ=WEEKLY;INTERVAL=2;COUNT=3", []string{"2026-12-05", "2026-12-19", "2027-01-02"}},
		"every third day":           {"20261205", "FREQ=DAILY;INTERVAL=3;COUNT=3", []string{"2026-12-05", "2026-12-08", "2026-12-11"}},
		"second Tuesday":            {"20261208", "FREQ=MONTHLY;BYDAY=2TU;COUNT=3", []string{"2026-12-08", "2027-01-12", "2027-02-09"}},
		"last Friday":               {"20261225", "FREQ=MONTHLY;BYDAY=-1FR;COUNT=2", []string{"2026-12-25", "2027-01-29"}},
		"a day of the month":        {"20261231", "FREQ=MONTHLY;COUNT=3", []string{"2026-12-31", "2027-01-31", "2027-03-31"}},
		"the last day":              {"20261231", "FREQ=MONTHLY;BYMONTHDAY=-1;COUNT=3", []string{"2026-12-31", "2027-01-31", "2027-02-28"}},
		"yearly":                    {"20261229", "FREQ=YEARLY;COUNT=2", []string{"2026-12-29", "2027-12-29"}},
		"no end stops at the limit": {"20271217", "FREQ=WEEKLY", []string{"2027-12-17", "2027-12-24", "2027-12-31"}},
	} {
		t.Run(name, func(t *testing.T) {
			want(t, dates(t, "SUMMARY:休館\nDTSTART;VALUE=DATE:"+c.start+"\nRRULE:"+c.rule), c.dates...)
		})
	}
}

func TestATimedRepeatEndsAtItsUntil(t *testing.T) {
	want(t, dates(t, "SUMMARY:自習室開放\nDTSTART;TZID=Asia/Tokyo:20261201T090000\nDTEND;TZID=Asia/Tokyo:20261201T170000\n"+
		"RRULE:FREQ=DAILY;UNTIL=20261202T145959Z"), "2026-12-01", "2026-12-02")
}

func TestADayTakenOutOfARepeatIsNotCounted(t *testing.T) {
	want(t, dates(t, "SUMMARY:休館\nDTSTART;TZID=Asia/Tokyo:20261201T090000\n"+
		"RRULE:FREQ=DAILY;COUNT=4\nEXDATE;TZID=Asia/Tokyo:20261202T090000,20261203T090000"),
		"2026-12-01", "2026-12-04")
}

func TestOneDayOfARepeatCanBeMovedRenamedOrCancelled(t *testing.T) {
	change := func(day, extra string) string {
		return "UID:a@google.com\nRECURRENCE-ID;VALUE=DATE:" + day + "\n" + extra
	}
	want(t, dates(t,
		"UID:a@google.com\nSUMMARY:休館\nDTSTART;VALUE=DATE:20261201\nRRULE:FREQ=WEEKLY;COUNT=4",
		change("20261208", allDay("休館", "20261210", "20261211")), // moved
		change("20261215", allDay("開館", "20261215", "20261216")), // renamed
		change("20261222", allDay("休館", "20261222", "20261223")+"\nSTATUS:CANCELLED"),
	), "2026-12-01", "2026-12-10")
}

func TestARepeatThatIsNotUnderstoodIsReported(t *testing.T) {
	days, skipped, err := Days(calendar("SUMMARY:休館\nDTSTART;VALUE=DATE:20261231\n"+
		"RRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1"), words, until)
	if err != nil || len(days) != 1 || days[0].Date != "2026-12-31" || !slices.Equal(skipped, []string{"休館"}) {
		t.Fatal(days, skipped, err)
	}
}

func TestAPageThatIsNotACalendarIsRejected(t *testing.T) {
	if _, _, err := Days([]byte("<html>ログインしてください</html>"), words, until); err == nil {
		t.Error("accepted")
	}
}

func TestTheAddressHasToBeSecure(t *testing.T) {
	for in, out := range map[string]string{
		"  https://www.osaka-sandai.ac.jp/a.html#calender \n": "https://www.osaka-sandai.ac.jp/a.html#calender",
	} {
		if got, err := Address(in); err != nil || got != out {
			t.Errorf("Address(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "calendar.google.com/x.ics", "http://calendar.google.com/x.ics", "file:///c:/x.ics", "https://"} {
		if got, err := Address(in); err == nil {
			t.Errorf("Address(%q) = %q, want an error", in, got)
		}
	}
}

// A page shows calendars through Google's embed address, which names each one,
// usually in base64. The page writes & as a character reference.
func TestCalendarsShownInAPage(t *testing.T) {
	id := func(s string) string { return base64.RawStdEncoding.EncodeToString([]byte(s)) }
	embed := "https://calendar.google.com/calendar/embed?height=600&#038;ctz=Asia%2FTokyo" +
		"&#038;src=" + id("c_1@group.calendar.google.com") +
		"&#038;src=ja.japanese%23holiday%40group.v.calendar.google.com" +
		"&amp;src=" + id("c_1@group.calendar.google.com") + "&#038;color=%239e69af"
	page := `<p><iframe src="https://example.com/ad.html"></iframe><iframe src="` + embed + `" width="800"></iframe></p>`

	got := Embedded([]byte(page))
	if !slices.Equal(got, []string{
		"https://calendar.google.com/calendar/ical/c_1@group.calendar.google.com/public/basic.ics",
		"https://calendar.google.com/calendar/ical/ja.japanese%23holiday@group.v.calendar.google.com/public/basic.ics",
	}) {
		t.Errorf("got %q", got)
	}
	if got := Embedded([]byte("<html>カレンダーは準備中です</html>")); len(got) != 0 {
		t.Errorf("got %q from a page without one", got)
	}
}

func TestFetch(t *testing.T) {
	const secret = "private-0123456789"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "gone"):
			http.NotFound(w, r)
		case strings.Contains(r.URL.Path, "huge"):
			w.Write(make([]byte, 11<<20))
		default:
			w.Write(calendar())
		}
	}))
	client := server.Client()

	if data, err := Fetch(client, server.URL+"/"+secret+"/basic.ics"); err != nil || !strings.HasPrefix(string(data), "BEGIN:VCALENDAR") {
		t.Fatal(err)
	}
	// The messages are shown on the screen: they leave out the long address.
	failures := []string{server.URL + "/" + secret + "/gone", server.URL + "/" + secret + "/huge"}
	for _, address := range failures {
		if _, err := Fetch(client, address); err == nil || strings.Contains(err.Error(), secret) {
			t.Errorf("error: %v", err)
		}
	}
	server.Close()
	if _, err := Fetch(client, server.URL+"/"+secret+"/basic.ics"); err == nil || strings.Contains(err.Error(), secret) {
		t.Errorf("error with no connection: %v", err)
	}
}
