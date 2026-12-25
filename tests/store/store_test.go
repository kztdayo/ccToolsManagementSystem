package store_test

import (
	"archive/zip"
	"bytes"
	"cctools/internal/label"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	. "cctools/internal/store"
	"cctools/internal/userdb"
	"cctools/tests/userdbtest"
)

// The ccgateman database behind each test store.
var ccgates = map[*Store]*userdbtest.DB{}

type clock struct{ t time.Time }

func (c *clock) set(s string) {
	v, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	if err != nil {
		panic(err)
	}
	c.t = v
}

func newStore(t *testing.T) (*Store, *clock) {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ccgates[s] = userdbtest.New(t)
	s.Directory = userdb.File(ccgates[s].Path)
	c := &clock{}
	c.set("2026-12-24 10:00")
	s.Now = func() time.Time { return c.t }
	return s, c
}

func mustAdd(t *testing.T, s *Store, name string, count int) []string {
	t.Helper()
	jans, err := s.AddTool(name, count, true)
	if err != nil {
		t.Fatal(err)
	}
	return jans
}

// mustUser registers someone in ccgateman and looks them up as the screen does.
func mustUser(t *testing.T, s *Store, name, card, student string) User {
	t.Helper()
	ccgates[s].Add(2026, card, student, name)
	lookup, input := s.UserByCard, card
	if card == "" {
		lookup, input = s.UserByStudentNo, student
	}
	u, ok, err := lookup(input)
	if err != nil || !ok {
		t.Fatalf("lookup %q: ok=%v err=%v", input, ok, err)
	}
	return u
}

func mustBorrow(t *testing.T, s *Store, u User, jans ...string) {
	t.Helper()
	if err := s.Borrow(jans, u.ID, MethodCard); err != nil {
		t.Fatal(err)
	}
}

func status(t *testing.T, s *Store, code string) string {
	t.Helper()
	it, ok, err := s.Item(code)
	if err != nil || !ok {
		t.Fatalf("Item(%s): ok=%v err=%v", code, ok, err)
	}
	return it.Status
}

func scanIdle(t *testing.T, s *Store, in string) ScanResult {
	t.Helper()
	r, err := s.ScanIdle(in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func scanBorrow(t *testing.T, s *Store, in string) ScanResult {
	t.Helper()
	r, err := s.ScanBorrow(in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAddToolNumbersUnitsAndContinuesForTheSameName(t *testing.T) {
	s, _ := newStore(t)
	first := mustAdd(t, s, "電動ドライバー", 2)
	other := mustAdd(t, s, "ペンチ", 1)
	more := mustAdd(t, s, "電動ドライバー", 1)

	got := strings.Join(append(append(first, other...), more...), ",")
	want := "2000000100012,2000000100029,2000000200019,2000000100036"
	if got != want {
		t.Fatalf("codes = %s, want %s", got, want)
	}
}

func TestAddToolRejectsBadInput(t *testing.T) {
	s, _ := newStore(t)
	mustAdd(t, s, "ペンチ", 1)
	if _, err := s.AddTool("  ", 1, true); err == nil {
		t.Error("empty name accepted")
	}
	if _, err := s.AddTool("きり", 0, true); err == nil {
		t.Error("count 0 accepted")
	}
	if _, err := s.AddTool("ペンチ", 1, false); err == nil {
		t.Error("same name registered both with and without a code")
	}
}

func TestIdleScanOffersBorrowThenReturnsOnTheNextScan(t *testing.T) {
	s, _ := newStore(t)
	code := mustAdd(t, s, "ペンチ", 1)[0]
	u := mustUser(t, s, "利用者A", "card-a", "S001")

	if r := scanIdle(t, s, code); r.Kind != ScanBorrowable || r.Item.JAN != code {
		t.Fatalf("available item: %+v", r)
	}
	mustBorrow(t, s, u, code)
	if status(t, s, code) != StatusLoaned {
		t.Fatal("not loaned")
	}

	r := scanIdle(t, s, code)
	if r.Kind != ScanReturned || r.Loan.ToolName != "ペンチ" || status(t, s, code) != StatusStock {
		t.Fatalf("return: %+v", r)
	}
}

func TestIdleScanOfOtherInput(t *testing.T) {
	s, _ := newStore(t)
	code := mustAdd(t, s, "ペンチ", 1)[0]
	mustUser(t, s, "利用者A", "card-a", "")

	for _, in := range []string{"2000009900019", "4901234567894", "zzz", ""} {
		if r := scanIdle(t, s, in); r.Kind != ScanUnknown || r.Message == "" {
			t.Errorf("ScanIdle(%q) = %+v", in, r)
		}
	}
	if r := scanIdle(t, s, "card-a"); r.Kind != ScanBlocked {
		t.Errorf("card on the idle screen: %+v", r)
	}
	if err := s.SetItemStatus(code, StatusRepair); err != nil {
		t.Fatal(err)
	}
	if r := scanIdle(t, s, code); r.Kind != ScanBlocked {
		t.Errorf("item under repair: %+v", r)
	}
}

func TestBorrowScanTellsToolsFromCards(t *testing.T) {
	s, _ := newStore(t)
	jans := mustAdd(t, s, "ペンチ", 2)
	u := mustUser(t, s, "利用者A", "ab123", "")
	mustBorrow(t, s, u, jans[1])

	if r := scanBorrow(t, s, "ａｂ１２３"); r.Kind != ScanUser || r.User.ID != u.ID {
		t.Fatalf("full-width card: %+v", r)
	}
	if r := scanBorrow(t, s, jans[0]); r.Kind != ScanBorrowable {
		t.Fatalf("tool: %+v", r)
	}
	if r := scanBorrow(t, s, jans[1]); r.Kind != ScanBlocked || status(t, s, jans[1]) != StatusLoaned {
		t.Fatalf("loaned tool must not be returned from the borrow screen: %+v", r)
	}
	if r := scanBorrow(t, s, "nobody"); r.Kind != ScanUnknown {
		t.Fatalf("unknown card: %+v", r)
	}
}

func TestOnlyRegisteredStudentNumbersAreAccepted(t *testing.T) {
	s, _ := newStore(t)
	u := mustUser(t, s, "利用者A", "", "S001")

	got, ok, err := s.UserByStudentNo("Ｓ００１")
	if err != nil || !ok || got.ID != u.ID {
		t.Fatalf("registered: %+v %v %v", got, ok, err)
	}
	for _, in := range []string{"S999", ""} {
		if _, ok, _ := s.UserByStudentNo(in); ok {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestOnlyTheIDAndNameAreCopiedWhenSomeoneBorrows(t *testing.T) {
	s, _ := newStore(t)
	code := mustAdd(t, s, "ペンチ", 1)[0]
	db := ccgates[s]
	db.Add(2024, "card-a", "S001", "利用者A")

	first, ok, err := s.UserByCard("card-a")
	if err != nil || !ok || first.Name != "利用者A" {
		t.Fatalf("past registration: %+v %v %v", first, ok, err)
	}
	// ccgateman renames them: the next lookup follows, without a second copy.
	db.Exec(`UPDATE registered_users SET name = '利用者A改'`)
	second, ok, err := s.UserByStudentNo("S001")
	if err != nil || !ok || second.ID != first.ID || second.Name != "利用者A改" {
		t.Fatalf("renamed: %+v %v %v", second, ok, err)
	}
	mustBorrow(t, s, second, code)

	// Removed from ccgateman: the loan still shows who has the tool.
	db.Exec(`DELETE FROM registered_users`)
	loans, err := s.OpenLoans()
	if err != nil || len(loans) != 1 || loans[0].UserName != "利用者A改" {
		t.Fatalf("loans = %+v %v", loans, err)
	}
	var cards int
	if err := DBForTest(s).QueryRow(`SELECT COUNT(*) FROM users WHERE card_no IS NOT NULL`).Scan(&cards); err != nil || cards != 0 {
		t.Fatalf("card IDs kept: %d %v", cards, err)
	}
}

func TestSomeoneWithoutAStudentNumberIsCopiedOnce(t *testing.T) {
	s, _ := newStore(t)
	first := mustUser(t, s, "利用者A", "card-a", "")
	again, ok, err := s.UserByCard("card-a")
	if err != nil || !ok || again.ID != first.ID {
		t.Fatalf("%+v %v %v", again, ok, err)
	}
}

func TestToolsStillWorkWhenTheUserDBCannotBeRead(t *testing.T) {
	s, _ := newStore(t)
	jans := mustAdd(t, s, "ペンチ", 2)
	mustBorrow(t, s, mustUser(t, s, "利用者A", "card-a", ""), jans[0])
	s.Directory = userdb.File("")

	if r := scanIdle(t, s, "2000009900019"); r.Kind != ScanUnknown {
		t.Errorf("unregistered tool code: %+v", r)
	}
	if r := scanIdle(t, s, jans[1]); r.Kind != ScanBorrowable {
		t.Errorf("tool on the shelf: %+v", r)
	}
	if r := scanIdle(t, s, jans[0]); r.Kind != ScanReturned {
		t.Errorf("return: %+v", r)
	}
	if _, err := s.ScanBorrow("card-a"); err == nil {
		t.Error("a card was judged without the user DB")
	}
}

func TestBorrowIsAllOrNothing(t *testing.T) {
	s, _ := newStore(t)
	jans := mustAdd(t, s, "ペンチ", 3)
	u := mustUser(t, s, "利用者A", "card-a", "")
	mustBorrow(t, s, u, jans[2])

	for name, list := range map[string][]string{
		"one already loaned": {jans[0], jans[2]},
		"duplicate":          {jans[0], jans[0]},
		"unregistered":       {jans[0], "2000009900019"},
		"empty":              {},
	} {
		if err := s.Borrow(list, u.ID, MethodCard); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := s.Borrow([]string{jans[0]}, 999, MethodCard); err == nil {
		t.Error("unknown user accepted")
	}
	if status(t, s, jans[0]) != StatusStock {
		t.Fatal("a failed borrow changed the status")
	}
}

func TestUndoReturn(t *testing.T) {
	s, _ := newStore(t)
	code := mustAdd(t, s, "ペンチ", 1)[0]
	u := mustUser(t, s, "利用者A", "card-a", "")
	mustBorrow(t, s, u, code)

	r := scanIdle(t, s, code)
	if err := s.UndoReturn(r.Loan.ID, r.PrevStatus); err != nil {
		t.Fatal(err)
	}
	loans, err := s.OpenLoans()
	if err != nil || len(loans) != 1 || status(t, s, code) != StatusLoaned {
		t.Fatalf("after undo: %+v %v", loans, err)
	}

	r = scanIdle(t, s, code)
	mustBorrow(t, s, u, code)
	if err := s.UndoReturn(r.Loan.ID, r.PrevStatus); err == nil {
		t.Fatal("undo after the item was borrowed again must fail")
	}
}

func TestOpenLoansListOverdueFirst(t *testing.T) {
	s, c := newStore(t)
	jans := mustAdd(t, s, "ペンチ", 2)
	u := mustUser(t, s, "利用者A", "card-a", "")
	mustBorrow(t, s, u, jans[0])
	c.set("2026-12-29 09:00")
	mustBorrow(t, s, u, jans[1])

	loans, err := s.OpenLoans()
	if err != nil || len(loans) != 2 {
		t.Fatal(loans, err)
	}
	if loans[0].JAN != jans[0] || loans[0].OverdueDays != 1 || loans[0].Deadline != "2026-12-28" {
		t.Fatalf("first = %+v", loans[0])
	}
	items, err := s.Items()
	if err != nil || items[0].OverdueDays != 1 || items[1].OverdueDays != 0 {
		t.Fatalf("items = %+v %v", items, err)
	}

	// Registering the 28th as closed moves the deadline to the 29th.
	if err := s.SaveHolidayMonth("2026-12", []Holiday{{Date: "2026-12-28", Type: HolidayClosed}}); err != nil {
		t.Fatal(err)
	}
	loans, err = s.OpenLoans()
	if err != nil || loans[0].OverdueDays != 0 || loans[0].Deadline != "2026-12-29" {
		t.Fatalf("after holiday: %+v %v", loans, err)
	}
}

func TestStatusChanges(t *testing.T) {
	s, _ := newStore(t)
	code := mustAdd(t, s, "ペンチ", 1)[0]
	u := mustUser(t, s, "利用者A", "card-a", "")
	mustBorrow(t, s, u, code)

	if err := s.SetItemStatus(code, StatusRepair); err == nil {
		t.Error("a loaned item cannot go to repair")
	}
	if err := s.SetItemStatus(code, StatusStock); err == nil {
		t.Error("a loaned item is returned, not reset")
	}
	if err := s.SetItemStatus(code, StatusLoaned); err == nil {
		t.Error("loaned is only set by borrowing")
	}
	if err := s.SetItemStatus(code, StatusLost); err != nil {
		t.Fatal(err)
	}
	// Bringing a lost item back closes its loan.
	if r := scanIdle(t, s, code); r.Kind != ScanReturned || r.PrevStatus != StatusLost {
		t.Fatalf("return of a lost item: %+v", r)
	}
	if status(t, s, code) != StatusStock {
		t.Fatal("not back in stock")
	}
}

func TestCodelessTools(t *testing.T) {
	s, _ := newStore(t)
	if _, err := s.AddTool("ビット一式", 2, false); err != nil {
		t.Fatal(err)
	}
	u := mustUser(t, s, "利用者A", "card-a", "")

	tools, err := s.Tools()
	if err != nil || len(tools) != 1 || tools[0].HasCode || tools[0].Available != 2 {
		t.Fatal(tools, err)
	}
	first, err := s.PickStock(tools[0].ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.PickStock(tools[0].ID, []string{first.JAN})
	if err != nil || second.JAN == first.JAN {
		t.Fatal(second, err)
	}
	if _, err := s.PickStock(tools[0].ID, []string{first.JAN, second.JAN}); err == nil {
		t.Fatal("picked more units than exist")
	}
	mustBorrow(t, s, u, first.JAN)

	list, err := s.CodelessTools()
	if err != nil || len(list) != 1 || list[0].Tool.Available != 1 || len(list[0].Loans) != 1 {
		t.Fatal(list, err)
	}
	if _, _, err := s.ReturnLoan(list[0].Loans[0].ID); err != nil {
		t.Fatal(err)
	}
	if status(t, s, first.JAN) != StatusStock {
		t.Fatal("not returned")
	}
	if _, _, err := s.ReturnLoan(list[0].Loans[0].ID); err == nil {
		t.Fatal("returned twice")
	}
}

func TestDailyCheckIsRecordedOncePerSlot(t *testing.T) {
	s, c := newStore(t)
	code := mustAdd(t, s, "ペンチ", 1)[0]
	u := mustUser(t, s, "利用者A", "card-a", "")

	c.set("2026-12-24 09:10")
	if ran, err := s.RunDueCheck(); err != nil || !ran {
		t.Fatal(ran, err)
	}
	if ran, err := s.RunDueCheck(); err != nil || ran {
		t.Fatal("ran twice for one slot", err)
	}
	mustBorrow(t, s, u, code)
	c.set("2026-12-24 19:20")
	if _, err := s.RunDueCheck(); err != nil {
		t.Fatal(err)
	}
	// The PC was off until the next afternoon: only the latest slot runs, marked late.
	c.set("2027-01-05 13:00")
	if _, err := s.RunDueCheck(); err != nil {
		t.Fatal(err)
	}

	checks, err := s.Checks(10)
	if err != nil || len(checks) != 3 {
		t.Fatal(checks, err)
	}
	late, evening, morning := checks[0], checks[1], checks[2]
	if morning.Result != ResultAllBack || morning.Late {
		t.Errorf("morning = %+v", morning)
	}
	if evening.Result != ResultOut || len(evening.Loans) != 1 || evening.Loans[0].UserName != "利用者A" {
		t.Errorf("evening = %+v", evening)
	}
	if late.Result != ResultOverdue || !late.Late || !strings.HasPrefix(late.ScheduledAt, "2027-01-05T09:10") {
		t.Errorf("late = %+v", late)
	}
}

func TestNoCheckBeforeAnythingIsRegistered(t *testing.T) {
	s, _ := newStore(t)
	if ran, err := s.RunDueCheck(); err != nil || ran {
		t.Fatal(ran, err)
	}
}

func TestShelfCountRecordsMismatchOnly(t *testing.T) {
	s, _ := newStore(t)
	jans := mustAdd(t, s, "ペンチ", 3)
	tools, _ := s.Tools()
	if err := s.SetToolLocation(tools[0].ID, "棚A"); err != nil {
		t.Fatal(err)
	}
	mustBorrow(t, s, mustUser(t, s, "利用者A", "card-a", ""), jans[0])

	shelves, err := s.Shelves()
	if err != nil || len(shelves) != 1 || shelves[0].Location != "棚A" || shelves[0].Expected != 2 {
		t.Fatal(shelves, err)
	}
	miss, err := s.SaveShelfCount(map[string]int{"棚A": 2})
	if err != nil || len(miss) != 0 {
		t.Fatal(miss, err)
	}
	miss, err = s.SaveShelfCount(map[string]int{"棚A": 1})
	if err != nil || len(miss) != 1 || miss[0].Expected != 2 || miss[0].Actual != 1 {
		t.Fatal(miss, err)
	}
	checks, err := s.Checks(10)
	if err != nil || len(checks) != 1 || checks[0].Kind != KindShelf || len(checks[0].Mismatches) != 1 {
		t.Fatal(checks, err)
	}
	if _, err := s.SaveShelfCount(map[string]int{"ない棚": 1}); err == nil {
		t.Error("unknown location accepted")
	}
}

func TestHolidayMonths(t *testing.T) {
	s, _ := newStore(t)
	if reg, _, err := s.HolidayMonth("2027-01"); err != nil || reg {
		t.Fatal(reg, err)
	}
	days := []Holiday{{Date: "2027-01-01", Type: HolidayNational, Name: "元日"}, {Date: "2027-01-02", Type: HolidayClosed}}
	if err := s.SaveHolidayMonth("2027-01", days); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveHolidayMonth("2027-01", days[:1]); err != nil {
		t.Fatal(err)
	}
	reg, got, err := s.HolidayMonth("2027-01")
	if err != nil || !reg || len(got) != 1 || got[0].Name != "元日" {
		t.Fatal(reg, got, err)
	}
	if err := s.SaveHolidayMonth("2027-02", []Holiday{{Date: "2027-03-01", Type: HolidayClosed}}); err == nil {
		t.Error("date outside the month accepted")
	}
	if reg, _, _ := s.HolidayMonth("2027-02"); reg {
		t.Error("a rejected save registered the month")
	}
}

func TestPublicStatusHasCountsOnly(t *testing.T) {
	s, _ := newStore(t)
	jans := mustAdd(t, s, "電動ドライバー", 5)
	u := mustUser(t, s, "利用者A", "card-a", "S001")
	mustBorrow(t, s, u, jans[0])
	if err := s.SetItemStatus(jans[1], StatusLost); err != nil {
		t.Fatal(err)
	}

	got, err := s.PublicStatus()
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	if got[0] != (PublicTool{Name: "電動ドライバー", Available: 3, Total: 5}) {
		t.Fatalf("got %+v", got[0])
	}
}

func TestCSVFormat(t *testing.T) {
	s, c := newStore(t)
	jans := mustAdd(t, s, "電動ドライバー", 2)
	a := mustUser(t, s, "利用者A", "card-a", "")
	b := mustUser(t, s, "=HYPERLINK(1)", "card-b", "")
	mustBorrow(t, s, a, jans[0])
	mustBorrow(t, s, b, jans[1])
	c.set("2026-12-25 09:00")
	scanIdle(t, s, jans[0])

	var buf bytes.Buffer
	if err := s.WriteCSV(&buf); err != nil {
		t.Fatal(err)
	}
	want := "\ufeff名前,工具名,工具コード,貸出日付,返却日付\r\n" +
		`利用者A,電動ドライバー,"=""2000000100012""",2026-12-24,2026-12-25` + "\r\n" +
		`'=HYPERLINK(1),電動ドライバー,"=""2000000100029""",2026-12-24,` + "\r\n"
	if buf.String() != want {
		t.Fatalf("csv =\n%q\nwant\n%q", buf.String(), want)
	}
}

// One row for each unit that carries a label, wherever it is now.
func TestCodeCSVListsTheLabelledUnits(t *testing.T) {
	s, _ := newStore(t)
	drivers := mustAdd(t, s, "電動ドライバー", 3)
	typed := mustAdd(t, s, "=SUM(1)", 1)
	if _, err := s.AddTool("ヤスリ", 1, false); err != nil {
		t.Fatal(err)
	}
	mustBorrow(t, s, mustUser(t, s, "利用者A", "card-a", ""), drivers[0])
	if err := s.DeleteUnits(drivers[2:]); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := s.WriteCodeCSV(&buf); err != nil {
		t.Fatal(err)
	}
	want := "\ufeff工具コード,工具名\r\n" +
		`"=""` + drivers[0] + `""",電動ドライバー` + "\r\n" +
		`"=""` + drivers[1] + `""",電動ドライバー` + "\r\n" +
		`"=""` + typed[0] + `""",'=SUM(1)` + "\r\n"
	if buf.String() != want {
		t.Fatalf("csv =\n%q\nwant\n%q", buf.String(), want)
	}
}

// The columns are those of the equipment label in TEPRA's software (SPC10), which
// draws the barcode itself from the digits: for JAN-13 it takes twelve and adds
// the check digit.
func TestCodeExcelFillsTepraEquipmentLabels(t *testing.T) {
	s, _ := newStore(t)
	drivers := mustAdd(t, s, "電動ドライバー", 2)
	typed := mustAdd(t, s, "=SUM(1)", 1)
	if _, err := s.AddTool("ヤスリ", 1, false); err != nil {
		t.Fatal(err)
	}
	items, err := s.Items()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetToolLocation(items[0].ToolID, "棚A"); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := s.WriteCodeExcel(&buf); err != nil {
		t.Fatal(err)
	}
	got, parts := workbook(t, buf.Bytes())
	want := [][]string{
		{"備品名", "資産種別", "管理番号", "バーコード", "見本"},
		{"電動ドライバー", "棚A", drivers[0], drivers[0][:12]},
		{"電動ドライバー", "棚A", drivers[1], drivers[1][:12]},
		{"=SUM(1)", "", typed[0], typed[0][:12]},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sheet = %q\nwant %q", got, want)
	}
	for i, code := range append(drivers, typed...) {
		picture, err := label.BarcodePNG(code)
		if err != nil {
			t.Fatal(err)
		}
		if got := parts[fmt.Sprintf("xl/media/image%d.png", i+1)]; len(picture) == 0 || !bytes.Equal(got, picture) {
			t.Errorf("picture %d is not the barcode of %s", i+1, code)
		}
	}
}

// workbook reads the cell texts of the first sheet of an xlsx file, and its parts.
func workbook(t *testing.T, data []byte) ([][]string, map[string][]byte) {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string][]byte{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		if parts[f.Name], err = io.ReadAll(r); err != nil {
			t.Fatal(err)
		}
		r.Close()
	}
	var sheet struct {
		Rows []struct {
			Texts []string `xml:"c>is>t"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(parts["xl/worksheets/sheet1.xml"], &sheet); err != nil {
		t.Fatal(err)
	}
	rows := [][]string{}
	for _, row := range sheet.Rows {
		rows = append(rows, row.Texts)
	}
	return rows, parts
}

func TestCodeExcelOfTheChosenUnitsOnly(t *testing.T) {
	s, _ := newStore(t)
	pliers := mustAdd(t, s, "ペンチ", 3)
	driver := mustAdd(t, s, "ドライバー", 1)[0]
	chalk, err := s.AddTool("チョーク", 1, false)
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := s.WriteCodeExcelOf(&buf, []string{driver, pliers[2], pliers[0]}); err != nil {
		t.Fatal(err)
	}
	got, parts := workbook(t, buf.Bytes())
	want := [][]string{ // in the order of the codes, as the whole list is
		{"備品名", "資産種別", "管理番号", "バーコード", "見本"},
		{"ペンチ", "", pliers[0], pliers[0][:12]},
		{"ペンチ", "", pliers[2], pliers[2][:12]},
		{"ドライバー", "", driver, driver[:12]},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sheet = %q\nwant %q", got, want)
	}
	if parts["xl/media/image3.png"] == nil || parts["xl/media/image4.png"] != nil {
		t.Error("there is not one picture for each chosen unit")
	}

	// Nothing is written for a list that holds something without a label.
	if err := s.DeleteUnits([]string{pliers[1]}); err != nil {
		t.Fatal(err)
	}
	for name, codes := range map[string][]string{
		"nothing chosen": nil,
		"codeless":       {pliers[0], chalk[0]},
		"deleted":        {pliers[1]},
		"unknown":        {"2000000000000"},
	} {
		var out bytes.Buffer
		if err := s.WriteCodeExcelOf(&out, codes); err == nil || out.Len() != 0 {
			t.Errorf("%s: %d bytes, %v", name, out.Len(), err)
		}
	}
}

func TestBackupAndSettings(t *testing.T) {
	s, _ := newStore(t)
	mustAdd(t, s, "ペンチ", 1)
	if err := s.SetSetting("k", "v1"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("k", "v2"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "copy.db")
	for range 2 { // a second backup on the same day replaces the first
		if err := s.BackupTo(path); err != nil {
			t.Fatal(err)
		}
	}
	copied, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	v, err := copied.Setting("k")
	items, err2 := copied.Items()
	if err != nil || err2 != nil || v != "v2" || len(items) != 1 {
		t.Fatal(v, items, err, err2)
	}
}
