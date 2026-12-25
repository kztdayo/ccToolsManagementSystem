package userdb_test

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"

	. "cctools/internal/userdb"
	"cctools/tests/userdbtest"
)

func find(t *testing.T, lookup func(string) (Person, bool, error), input string) (Person, bool) {
	t.Helper()
	p, ok, err := lookup(input)
	if err != nil {
		t.Fatal(err)
	}
	return p, ok
}

func TestByCardAcceptsAPastRegistrationAndUsesTheNewestName(t *testing.T) {
	db := userdbtest.New(t)
	db.Add(2023, "OLD1", "S002", "利用者B")
	db.Add(2024, "CARD1", "S001", "利用者A")
	db.Add(2026, "CARD2", "S001", "利用者A改") // same person with a new card
	f := File(db.Path)

	if p, ok := find(t, f.ByCard, "OLD1"); !ok || p.Name != "利用者B" {
		t.Errorf("registered only in a past year: %+v %v", p, ok)
	}
	if p, ok := find(t, f.ByCard, "CARD1"); !ok || p.Name != "利用者A改" || p.StudentNo != "S001" {
		t.Errorf("old card: %+v %v", p, ok)
	}
}

func TestByCardFollowsTheNewestHolderOfACard(t *testing.T) {
	db := userdbtest.New(t)
	db.Add(2024, "CARD1", "S001", "利用者A")
	db.Add(2026, "CARD1", "S009", "利用者Z") // the card was handed to someone else

	if p, ok := find(t, File(db.Path).ByCard, "CARD1"); !ok || p.Name != "利用者Z" {
		t.Errorf("%+v %v", p, ok)
	}
}

func TestByCardNormalizesAsCcgatemanDoes(t *testing.T) {
	db := userdbtest.New(t)
	db.Add(2026, "AB123", "S001", "利用者A")
	f := File(db.Path)

	for _, in := range []string{"AB123", "ab123", "ａｂ１２３", ";ab123?", "%ab123?", " ab123 "} {
		if _, ok := find(t, f.ByCard, in); !ok {
			t.Errorf("ByCard(%q) not found", in)
		}
	}
	for _, in := range []string{"AB999", "", ";?", "S001"} {
		if p, ok := find(t, f.ByCard, in); ok {
			t.Errorf("ByCard(%q) = %+v", in, p)
		}
	}
}

func TestByStudentNo(t *testing.T) {
	db := userdbtest.New(t)
	db.Add(2026, "CARD1", "s001", "利用者A")
	db.Add(2026, "STAFF", "", "番号なし")
	f := File(db.Path)

	if p, ok := find(t, f.ByStudentNo, "Ｓ００１"); !ok || p.Name != "利用者A" {
		t.Errorf("%+v %v", p, ok)
	}
	for _, in := range []string{"CARD1", "S999", ""} {
		if p, ok := find(t, f.ByStudentNo, in); ok {
			t.Errorf("ByStudentNo(%q) = %+v", in, p)
		}
	}
}

func TestAllListsEachPersonOnce(t *testing.T) {
	db := userdbtest.New(t)
	db.Add(2024, "C1", "S001", "い")
	db.Add(2026, "C2", "S001", "い改")
	db.Add(2025, "C3", "S002", "あ")
	db.Add(2026, "STAFF", "", "う") // no student number: the card ID identifies them

	people, err := File(db.Path).All()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range people {
		names = append(names, p.Name)
	}
	if len(names) != 3 || names[0] != "あ" || names[1] != "い改" || names[2] != "う" {
		t.Fatalf("names = %q", names)
	}
}

func TestReadsWhileCcgatemanIsRunningAndWhenItIsNot(t *testing.T) {
	db := userdbtest.New(t)
	db.Add(2026, "C1", "S001", "利用者A")
	f := File(db.Path)
	if _, ok := find(t, f.ByCard, "C1"); !ok {
		t.Error("not seen while the writer is open")
	}
	db.Close()
	if _, ok := find(t, f.ByCard, "C1"); !ok {
		t.Error("not seen after the writer closed")
	}
}

func TestNeverChangesTheDatabase(t *testing.T) {
	db := userdbtest.New(t)
	db.Add(2026, "C1", "S001", "利用者A")
	db.Close()
	before := hash(t, db.Path)
	f := File(db.Path)
	find(t, f.ByCard, "C1")
	find(t, f.ByStudentNo, "S001")
	if _, err := f.All(); err != nil {
		t.Fatal(err)
	}
	if hash(t, db.Path) != before {
		t.Error("the database file changed")
	}

	conn, err := OpenForTest(f)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, q := range []string{
		`UPDATE registered_users SET name = 'x'`,
		`DELETE FROM registered_users`,
		`CREATE TABLE t (a)`,
	} {
		if _, err := conn.Exec(q); err == nil {
			t.Errorf("%q was allowed", q)
		}
	}
}

func hash(t *testing.T, path string) [32]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(data)
}

func TestProblemsAreReportedAndNothingIsCreated(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "osuccgate.db")
	empty := filepath.Join(t.TempDir(), "other.db")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]File{"not set": "", "missing": File(missing), "not ccgateman's": File(empty)} {
		if _, _, err := f.ByCard("C1"); err == nil {
			t.Errorf("%s: ByCard did not fail", name)
		}
		if _, err := f.All(); err == nil {
			t.Errorf("%s: All did not fail", name)
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Error("a database was created at the missing path")
	}
}

func TestPathWithCharactersThatMeanSomethingInAURI(t *testing.T) {
	db := userdbtest.New(t)
	db.Add(2026, "C1", "S001", "利用者A")
	db.Close()
	dir := filepath.Join(t.TempDir(), "a b#c%20d 利用者")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(db.Path)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "osuccgate.db")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := find(t, File(path).ByCard, "C1"); !ok {
		t.Error("not found")
	}
}

func TestLocatePrefersTheSettingThenTheEnvironment(t *testing.T) {
	env := map[string]string{"CCTOOLS_USER_DB": "a.db", "OSUCCGATE_DB_PATH": "b.db"}
	get := func(k string) string { return env[k] }

	if f := Locate("set.db", get); f != "set.db" {
		t.Errorf("setting: %q", f)
	}
	// start-dev.bat points next to its own folder; show that path plainly.
	long := filepath.Join("app") + string(filepath.Separator) + ".." + string(filepath.Separator) + "c.db"
	if f := Locate(long, get); f != "c.db" {
		t.Errorf("not cleaned: %q", f)
	}
	if f := Locate("", get); f != "a.db" {
		t.Errorf("CCTOOLS_USER_DB: %q", f)
	}
	delete(env, "CCTOOLS_USER_DB")
	if f := Locate("", get); f != "b.db" {
		t.Errorf("OSUCCGATE_DB_PATH: %q", f)
	}
	delete(env, "OSUCCGATE_DB_PATH")
	if f := Locate("", get); f != "" {
		t.Errorf("nothing: %q", f)
	}
}
