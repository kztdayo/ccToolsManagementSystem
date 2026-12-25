package app_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	. "cctools/internal/app"
	"cctools/internal/reminder"
	"cctools/internal/store"
	"cctools/internal/userdb"
	"cctools/tests/userdbtest"
)

// fakeMail stands in for Outlook.
type fakeMail struct {
	notReady error
	refuse   string // an address that fails
	sent     []reminder.Message
	open     int // sessions not closed
}

func (f *fakeMail) Ready() error { return f.notReady }

func (f *fakeMail) Open() (reminder.Session, error) {
	if f.notReady != nil {
		return nil, f.notReady
	}
	f.open++
	return f, nil
}

func (f *fakeMail) Send(m reminder.Message) error {
	if m.To == f.refuse {
		return errors.New("refused")
	}
	f.sent = append(f.sent, m)
	return nil
}

func (f *fakeMail) Close() { f.open-- }

// mailApp has an overdue student, an overdue member of staff and an overdue
// card holder without a number, and a mail program of its own.
func mailApp(t *testing.T) (*App, *fakeMail) {
	t.Helper()
	a := adminApp(t)
	mail := &fakeMail{}
	SetMailForTest(a, mail)

	db := userdbtest.New(t)
	db.Add(2026, "CARD1", "S26H060", "利用者A")
	db.Add(2026, "CARD2", "1001", "職員B")
	db.Exec(`UPDATE registered_users SET role_name = '教職員' WHERE student_no = '1001'`)
	db.Add(2026, "CARD3", "", "利用者C")
	StoreForTest(a).Directory = userdb.File(db.Path)

	codes := must(t)(a.AddTool("ペンチ", 4, ""))
	at := func(day int) {
		StoreForTest(a).Now = func() time.Time { return time.Date(2026, 12, day, 10, 0, 0, 0, time.Local) }
	}
	at(18)
	for card, lent := range map[string][]string{"CARD1": codes[:2], "CARD2": codes[2:3], "CARD3": codes[3:]} {
		u, ok, err := StoreForTest(a).UserByCard(card)
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		if err := StoreForTest(a).Borrow(lent, u.ID, store.MethodCard); err != nil {
			t.Fatal(err)
		}
	}
	at(24)
	return a, mail
}

func targets(t *testing.T, a *App) map[string]ReminderTarget {
	t.Helper()
	list, err := a.Reminders()
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]ReminderTarget{}
	for _, target := range list.Targets {
		byName[target.Name] = target
	}
	return byName
}

func TestRemindersSayWhoCanBeMailed(t *testing.T) {
	a, _ := mailApp(t)
	got := targets(t, a)
	student := got["利用者A"]
	if student.Address != "s26h060@ge.osaka-sandai.ac.jp" || student.Problem != "" ||
		student.Subject != reminder.Default.Subject ||
		!strings.Contains(student.Body, "・ペンチ ×2（貸出 12/18、期限 12/22）") {
		t.Errorf("student = %+v", student)
	}
	if staff := got["職員B"]; staff.Address != "" || !strings.Contains(staff.Problem, "教職員") {
		t.Errorf("staff = %+v", staff)
	}
	if card := got["利用者C"]; card.Address != "" || !strings.Contains(card.Problem, "学籍番号") {
		t.Errorf("no number = %+v", card)
	}
}

func TestSendingMailsTheChosenStudentsOnceADay(t *testing.T) {
	a, mail := mailApp(t)
	var everyone []int64
	for _, target := range targets(t, a) {
		everyone = append(everyone, target.UserID)
	}

	results, err := a.SendReminders(everyone)
	if err != nil || len(results) != 1 || results[0].Name != "利用者A" || results[0].Error != "" {
		t.Fatalf("results = %+v, %v", results, err)
	}
	if len(mail.sent) != 1 || mail.sent[0].To != "s26h060@ge.osaka-sandai.ac.jp" ||
		mail.sent[0].Subject != reminder.Default.Subject || !strings.HasPrefix(mail.sent[0].Body, "利用者Aさん\n") {
		t.Fatalf("sent = %+v", mail.sent)
	}
	if mail.open != 0 {
		t.Error("the mail program was not let go")
	}

	if !targets(t, a)["利用者A"].SentToday {
		t.Error("not recorded")
	}
	if _, err := a.SendReminders(everyone); err == nil || len(mail.sent) != 1 {
		t.Errorf("sent twice in a day: %v", err)
	}
	loans, err := a.Loans()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range loans {
		if (l.RemindedAt != "") != (l.UserName == "利用者A") {
			t.Errorf("%s: reminded %q", l.UserName, l.RemindedAt)
		}
	}
}

func TestAFailedMailIsReportedAndCanBeSentAgain(t *testing.T) {
	a, mail := mailApp(t)
	mail.refuse = "s26h060@ge.osaka-sandai.ac.jp"
	id := targets(t, a)["利用者A"].UserID
	results, err := a.SendReminders([]int64{id})
	if err != nil || len(results) != 1 || results[0].Error == "" {
		t.Fatalf("results = %+v, %v", results, err)
	}
	if targets(t, a)["利用者A"].SentToday {
		t.Error("recorded although it failed")
	}
	mail.refuse = ""
	if results, err = a.SendReminders([]int64{id}); err != nil || results[0].Error != "" {
		t.Errorf("again: %+v, %v", results, err)
	}
}

func TestNothingIsSentWhileOutlookIsNotReady(t *testing.T) {
	a, mail := mailApp(t)
	mail.notReady = errors.New("アカウントがありません")
	list, err := a.Reminders()
	if err != nil || list.Notice != "アカウントがありません" || len(list.Targets) != 3 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	id := targets(t, a)["利用者A"].UserID
	if _, err := a.SendReminders([]int64{id}); err != mail.notReady {
		t.Errorf("send: %v", err)
	}
	mail.notReady = nil // the failure did not leave the app "sending"
	if _, err := a.SendReminders([]int64{id}); err != nil {
		t.Errorf("after setting it up: %v", err)
	}
}

func TestTheSavedTemplateIsWhatGoesOut(t *testing.T) {
	a, mail := mailApp(t)
	// The line breaks a text box on Windows may give.
	if err := a.SaveMailTemplate(" {name}さん 返却のお願い ", "{name}さんへ\r\n{kougu} {kazu}個\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	settings, err := a.Settings()
	if err != nil || settings.MailSubject != "{name}さん 返却のお願い" || settings.MailBody != "{name}さんへ\n{kougu} {kazu}個" {
		t.Errorf("settings = %+v, %v", settings, err)
	}
	if err := a.SaveMailTemplate("件名", "{nanashi}"); err == nil {
		t.Error("saved a word that cannot be filled in")
	}
	student := targets(t, a)["利用者A"]
	if _, err := a.SendReminders([]int64{student.UserID}); err != nil {
		t.Fatal(err)
	}
	if len(mail.sent) != 1 || mail.sent[0].Subject != "利用者Aさん 返却のお願い" || mail.sent[0].Body != "利用者Aさんへ\nペンチ 2個\n" {
		t.Errorf("sent = %+v", mail.sent)
	}

	if err := a.SaveMailTemplate("", " \n "); err != nil {
		t.Fatal(err)
	}
	settings, err = a.Settings()
	if err != nil || settings.MailSubject != reminder.Default.Subject || settings.MailBody != reminder.Default.Body {
		t.Errorf("emptied: %+v, %v", settings, err)
	}
}

// The loan list ticks people by the ID that the reminders go by.
func TestTheLoanListSaysWhoBorrowed(t *testing.T) {
	a, _ := mailApp(t)
	loans, err := a.Loans()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(loans) // as the screen gets them
	if err != nil {
		t.Fatal(err)
	}
	var shown []struct {
		UserName string `json:"userName"`
		UserID   int64  `json:"userId"`
	}
	if err := json.Unmarshal(data, &shown); err != nil || len(shown) != 4 {
		t.Fatal(len(shown), err)
	}
	byName := targets(t, a)
	for _, l := range shown {
		if l.UserID == 0 || l.UserID != byName[l.UserName].UserID {
			t.Errorf("%s: user %d, want %d", l.UserName, l.UserID, byName[l.UserName].UserID)
		}
	}
}

func TestRemindersNeedTheAdminPassword(t *testing.T) {
	a, _ := mailApp(t)
	SetAdminForTest(a, false)
	if _, err := a.Reminders(); err != ErrNotAdminForTest {
		t.Errorf("list: %v", err)
	}
	if _, err := a.SendReminders([]int64{1}); err != ErrNotAdminForTest {
		t.Errorf("send: %v", err)
	}
	if err := a.SaveMailTemplate("件名", "本文"); err != ErrNotAdminForTest {
		t.Errorf("template: %v", err)
	}
}
