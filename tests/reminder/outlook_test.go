//go:build windows

package reminder_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	. "cctools/internal/reminder"
)

// fakeOutlook writes down what is done to Outlook, under the names of its
// object model.
type fakeOutlook struct {
	windows int32
	sendErr error
	done    []string
	held    int // objects handed out and not given back
}

type fakeObject struct {
	app  *fakeOutlook
	name string
}

func (f *fakeOutlook) hand(name string) fakeObject {
	f.held++
	return fakeObject{f, name}
}

func (o fakeObject) Get(name string, _ ...any) (any, error) {
	switch o.name + "." + name {
	case "Application.Explorers":
		return o.app.hand("Explorers"), nil
	case "Explorers.Count":
		return o.app.windows, nil
	}
	return nil, fmt.Errorf("no property %s.%s", o.name, name)
}

func (o fakeObject) Put(name string, value any) error {
	o.app.done = append(o.app.done, fmt.Sprintf("%s.%s=%v", o.name, name, value))
	return nil
}

func (o fakeObject) Call(name string, args ...any) (any, error) {
	o.app.done = append(o.app.done, fmt.Sprintf("%s.%s%v", o.name, name, args))
	switch o.name + "." + name {
	case "Application.GetNamespace":
		return o.app.hand("Namespace"), nil
	case "Namespace.GetDefaultFolder":
		return o.app.hand("Inbox"), nil
	case "Inbox.Display":
		return nil, nil
	case "Application.CreateItem":
		return o.app.hand("Mail"), nil
	case "Mail.Send":
		return nil, o.app.sendErr
	}
	return nil, fmt.Errorf("no method %s.%s", o.name, name)
}

func (o fakeObject) Release() { o.app.held-- }

func TestOutlookSendsANewItemForEachMail(t *testing.T) {
	f := &fakeOutlook{}
	s, err := NewOutlookSessionForTest(f.hand("Application"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(Message{To: "s26h060@ge.osaka-sandai.ac.jp", Subject: "件名", Body: "一行目\n二行目\n"}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	want := []string{
		"Application.GetNamespace[MAPI]",
		"Namespace.GetDefaultFolder[6]", // Outlook had no window: keep it running
		"Inbox.Display[]",
		"Application.CreateItem[0]",
		"Mail.To=s26h060@ge.osaka-sandai.ac.jp",
		"Mail.Subject=件名",
		"Mail.Body=一行目\r\n二行目\r\n",
		"Mail.Send[]",
	}
	if !reflect.DeepEqual(f.done, want) {
		t.Errorf("done = %q\nwant %q", f.done, want)
	}
	if f.held != 0 {
		t.Errorf("%d objects kept", f.held)
	}
}

func TestOutlookLeavesAnOpenWindowAlone(t *testing.T) {
	f := &fakeOutlook{windows: 1}
	s, err := NewOutlookSessionForTest(f.hand("Application"))
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if len(f.done) != 1 {
		t.Errorf("done = %q", f.done)
	}
	if f.held != 0 {
		t.Errorf("%d objects kept", f.held)
	}
}

func TestOutlookReportsWhatItRefuses(t *testing.T) {
	refused := errors.New("refused")
	f := &fakeOutlook{windows: 1, sendErr: refused}
	s, err := NewOutlookSessionForTest(f.hand("Application"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(Message{To: "a@example.jp"}); !errors.Is(err, refused) {
		t.Errorf("send: %v", err)
	}
	s.Close()
	if f.held != 0 {
		t.Errorf("%d objects kept", f.held)
	}
}

// The same adapter that drives Outlook, on parts every Windows has.
func TestComObjectsCarryValuesBothWays(t *testing.T) {
	leave, err := EnterCOMForTest()
	if err != nil {
		t.Fatal(err)
	}
	defer leave()

	dictionary, err := CreateObjectForTest("Scripting.Dictionary")
	if err != nil {
		t.Fatal(err)
	}
	defer dictionary.Release()
	const text = "【返却のお願い】𠮷\r\n二行目"
	if err := dictionary.Put("CompareMode", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := dictionary.Call("Add", "件名", text); err != nil {
		t.Fatal(err)
	}
	if n, err := dictionary.Get("Count"); err != nil || n != int32(1) {
		t.Errorf("Count = %#v, %v", n, err)
	}
	if got, err := dictionary.Get("Item", "件名"); err != nil || got != text {
		t.Errorf("Item = %#v, %v", got, err)
	}
	if _, err := dictionary.Call("NoSuchThing"); err == nil {
		t.Error("an unknown method succeeded")
	}

	files, err := CreateObjectForTest("Scripting.FileSystemObject")
	if err != nil {
		t.Fatal(err)
	}
	defer files.Release()
	drives, err := files.Get("Drives")
	if err != nil {
		t.Fatal(err)
	}
	inner, ok := drives.(Object)
	if !ok {
		t.Fatalf("Drives = %#v", drives)
	}
	defer inner.Release()
	if n, err := inner.Get("Count"); err != nil || n.(int32) < 1 {
		t.Errorf("Drives.Count = %#v, %v", n, err)
	}
}
