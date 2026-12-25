package main

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"cctools/internal/due"
	"cctools/internal/reminder"
	"cctools/internal/store"
	"cctools/internal/userdb"
)

// The text of the reminders. An empty setting means the default text.
const (
	settingMailSubject = "mail_subject"
	settingMailBody    = "mail_body"
)

var errSending = errors.New("督促メールを送信中です")

// ReminderTarget is one person past the deadline, and the mail for them.
type ReminderTarget struct {
	UserID    int64  `json:"userId"`
	Name      string `json:"name"`
	Address   string `json:"address"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
	Problem   string `json:"problem"`   // why no mail can go to them; "" if one can
	SentToday bool   `json:"sentToday"` // one a day is enough
}

// ReminderList is what the screen shows before sending.
type ReminderList struct {
	Notice  string           `json:"notice"` // why this PC cannot send; "" if it can
	Targets []ReminderTarget `json:"targets"`
}

// ReminderResult says how one mail went.
type ReminderResult struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Error   string `json:"error"`
}

type reminderMail struct {
	ReminderTarget
	loanIDs []int64
}

// mail is the program that sends: the classic Outlook of this PC.
func (a *App) mail() reminder.MailApp {
	if a.mailApp != nil {
		return a.mailApp
	}
	return reminder.Outlook{}
}

// mailTemplate is the text saved on the settings screen, or the default.
func (a *App) mailTemplate() (reminder.Template, error) {
	t := reminder.Default
	for key, field := range map[string]*string{settingMailSubject: &t.Subject, settingMailBody: &t.Body} {
		saved, err := a.st.Setting(key)
		if err != nil {
			return t, err
		}
		if saved != "" {
			*field = saved
		}
	}
	return t, nil
}

// SaveMailTemplate sets the text of the reminders. An empty subject or body
// goes back to the default one.
func (a *App) SaveMailTemplate(subject, body string) error {
	return a.adminDo(func() error {
		subject = strings.TrimSpace(subject)
		body = strings.TrimRightFunc(strings.ReplaceAll(body, "\r\n", "\n"), unicode.IsSpace)
		if err := (reminder.Template{Subject: subject, Body: body}).Check(); err != nil {
			return err
		}
		if err := a.st.SetSetting(settingMailSubject, subject); err != nil {
			return err
		}
		return a.st.SetSetting(settingMailBody, body)
	})
}

// addressOf finds where to write to a borrower, or says why that cannot be.
func (a *App) addressOf(studentNo string) (address, problem string, err error) {
	if studentNo == "" {
		return "", "学籍番号がありません", nil
	}
	person, found, err := a.st.Directory.ByStudentNo(studentNo)
	if err != nil {
		return "", "", err
	}
	if found && person.Role == userdb.RoleFaculty {
		return "", "教職員には学生用のアドレスがありません", nil
	}
	address, ok := reminder.Address(studentNo)
	if !ok {
		return "", "学籍番号の形を確認してください（" + studentNo + "）", nil
	}
	return address, "", nil
}

// reminderLines puts together what was taken on one day, by tool.
func reminderLines(loans []store.Loan) ([]reminder.Line, error) {
	var lines []reminder.Line
	at := map[string]int{}
	for _, l := range loans {
		borrowed, err := time.Parse(time.RFC3339, l.BorrowedAt)
		if err != nil {
			return nil, err
		}
		deadline, err := time.ParseInLocation(due.DateKey, l.Deadline, time.Local)
		if err != nil {
			return nil, err
		}
		borrowed = borrowed.In(time.Local)
		key := l.ToolName + "\n" + borrowed.Format(due.DateKey) + "\n" + l.Deadline
		i, seen := at[key]
		if !seen {
			i = len(lines)
			at[key] = i
			lines = append(lines, reminder.Line{Tool: l.ToolName, Borrowed: borrowed, Deadline: deadline})
		}
		lines[i].Count++
	}
	return lines, nil
}

func (a *App) reminderMails() ([]reminderMail, error) {
	overdues, err := a.st.Overdues()
	if err != nil {
		return nil, err
	}
	template, err := a.mailTemplate()
	if err != nil {
		return nil, err
	}
	var mails []reminderMail
	for _, o := range overdues {
		m := reminderMail{ReminderTarget: ReminderTarget{UserID: o.UserID, Name: o.Name, SentToday: o.Reminded}}
		if m.Address, m.Problem, err = a.addressOf(o.StudentNo); err != nil {
			return nil, err
		}
		lines, err := reminderLines(o.Loans)
		if err != nil {
			return nil, err
		}
		m.Subject, m.Body = template.Render(o.Name, lines)
		for _, l := range o.Loans {
			m.loanIDs = append(m.loanIDs, l.ID)
		}
		mails = append(mails, m)
	}
	return mails, nil
}

// Reminders lists the people past the deadline and the mail for each.
func (a *App) Reminders() (ReminderList, error) {
	return admin(a, func() (ReminderList, error) {
		list := ReminderList{Targets: []ReminderTarget{}}
		if err := a.mail().Ready(); err != nil {
			list.Notice = err.Error()
		}
		mails, err := a.reminderMails()
		for _, m := range mails {
			list.Targets = append(list.Targets, m.ReminderTarget)
		}
		return list, err
	})
}

// SendReminders mails the chosen people. Anyone who cannot be mailed, or was
// written to today, is left out. The lock is not held while sending, so that
// lending goes on.
func (a *App) SendReminders(userIDs []int64) ([]ReminderResult, error) {
	var mailApp reminder.MailApp
	mails, err := admin(a, func() (chosen []reminderMail, err error) {
		if a.sending {
			return nil, errSending
		}
		mailApp = a.mail()
		all, err := a.reminderMails()
		if err != nil {
			return nil, err
		}
		for _, m := range all {
			if m.Problem == "" && !m.SentToday && slices.Contains(userIDs, m.UserID) {
				chosen = append(chosen, m)
			}
		}
		if len(chosen) == 0 {
			return nil, errors.New("送る相手がいません")
		}
		a.sending = true
		return chosen, nil
	})
	if err != nil {
		return nil, err
	}
	defer func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.sending = false
	}()

	session, err := mailApp.Open()
	if err != nil {
		return nil, err
	}
	defer session.Close()
	var results []ReminderResult
	for _, m := range mails {
		r := ReminderResult{Name: m.Name, Address: m.Address}
		if err := session.Send(reminder.Message{To: m.Address, Subject: m.Subject, Body: m.Body}); err != nil {
			r.Error = err.Error()
		} else if err := a.recordReminder(m.loanIDs); err != nil {
			r.Error = "送信しましたが、記録できませんでした: " + err.Error()
		}
		results = append(results, r)
	}
	return results, nil
}

func (a *App) recordReminder(loanIDs []int64) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.st == nil {
		return errors.New("アプリを終了しています")
	}
	return a.st.SaveReminder(loanIDs)
}
