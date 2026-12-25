package reminder_test

import (
	"strings"
	"testing"
	"time"

	. "cctools/internal/reminder"
)

func day(month, d int) time.Time {
	return time.Date(2026, time.Month(month), d, 0, 0, 0, 0, time.Local)
}

func TestAddressIsTheStudentNumberAtTheSchool(t *testing.T) {
	for _, no := range []string{"s26h060", "S26H060", " S26H060 "} {
		if got, ok := Address(no); !ok || got != "s26h060@ge.osaka-sandai.ac.jp" {
			t.Errorf("Address(%q) = %q, %v", no, got, ok)
		}
	}
	for _, no := range []string{"", "s26 h060", "a@b.jp", "s26h060\r\nBcc: x@y.jp", "番号"} {
		if got, ok := Address(no); ok {
			t.Errorf("Address(%q) = %q", no, got)
		}
	}
}

var borrowed = []Line{
	{Tool: "ペンチ", Count: 2, Borrowed: day(12, 18), Deadline: day(12, 22)},
	{Tool: "きり", Count: 1, Borrowed: day(1, 5), Deadline: day(1, 8)},
}

func TestTheDefaultTemplateIsTheAgreedText(t *testing.T) {
	subject, body := Default.Render("利用者A", borrowed)
	if subject != "【返却のお願い】工具の返却期限が過ぎています" {
		t.Errorf("subject = %q", subject)
	}
	want := "利用者Aさん\n" +
		"次の工具の返却期限が過ぎています。\n" +
		"・ペンチ ×2（貸出 12/18、期限 12/22）\n" +
		"・きり ×1（貸出 01/05、期限 01/08）\n" +
		"早めに返却してください。返却済みの場合は担当者にお知らせください。\n"
	if body != want {
		t.Errorf("body =\n%s\nwant\n%s", body, want)
	}
}

func TestLinesAboutAToolAreRepeatedTogether(t *testing.T) {
	template := Template{Subject: "{name}さんへ", Body: "一覧\n{kougu}（{kazu}個）\n　期限 {kigen}\n\n以上、{name}さん"}
	subject, body := template.Render("利用者A", borrowed)
	want := "一覧\nペンチ（2個）\n　期限 12/22\nきり（1個）\n　期限 01/08\n\n以上、利用者Aさん\n"
	if subject != "利用者Aさんへ" || body != want {
		t.Errorf("subject %q, body %q", subject, body)
	}
}

func TestWhatIsFilledInIsNotReadAsAPlaceholder(t *testing.T) {
	_, body := Default.Render("{kigen}", []Line{{Tool: "{name}", Count: 1, Borrowed: day(12, 18), Deadline: day(12, 22)}})
	if !strings.HasPrefix(body, "{kigen}さん\n") || !strings.Contains(body, "・{name} ×1") {
		t.Errorf("body = %q", body)
	}
}

func TestWordsInBracesThatWouldGoOutAsTheyAreAreRefused(t *testing.T) {
	for _, good := range []Template{
		Default,
		{Subject: "{name}さん", Body: "{kougu}{kazu}{kashidashi}{kigen}{name} { は片方だけなら書けます"},
	} {
		if err := good.Check(); err != nil {
			t.Errorf("%+v: %v", good, err)
		}
	}
	for _, bad := range []Template{
		{Subject: "s", Body: "{nmae}さん"},
		{Subject: "s", Body: "｛name｝さん"},
		{Subject: "s", Body: "{count}個"},
		{Subject: "{kougu}の返却", Body: "b"}, // one subject for all the tools
	} {
		if bad.Check() == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
}
