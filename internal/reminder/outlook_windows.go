//go:build windows

package reminder

import (
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows/registry"
)

// Numbers of the Outlook object model.
const (
	olMailItem    = 0
	olFolderInbox = 6
)

// Outlook is the classic Outlook of this PC. The new Outlook for Windows cannot
// be driven by another program.
type Outlook struct{}

// Ready reads the registry only: starting an Outlook that has no account yet
// would open its set-up window.
func (Outlook) Ready() error {
	class, err := registry.OpenKey(registry.CLASSES_ROOT, `Outlook.Application\CLSID`, registry.QUERY_VALUE)
	if err != nil {
		return errors.New("このPCに従来版のOutlookがありません")
	}
	class.Close()
	noAccount := errors.New("従来版のOutlookを開いて、送信元のアカウントを設定してください")
	profiles, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Office\16.0\Outlook\Profiles`, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return noAccount
	}
	defer profiles.Close()
	if names, _ := profiles.ReadSubKeyNames(1); len(names) == 0 {
		return noAccount
	}
	return nil
}

// Open starts Outlook if it is not running.
func (o Outlook) Open() (Session, error) {
	if err := o.Ready(); err != nil {
		return nil, err
	}
	leave, err := enterCOM()
	if err != nil {
		return nil, err
	}
	app, err := createObject("Outlook.Application")
	if err != nil {
		leave()
		return nil, fmt.Errorf("Outlookを起動できません: %w", err)
	}
	s, err := newOutlookSession(app)
	if err != nil {
		leave()
		return nil, err
	}
	s.leave = leave
	return s, nil
}

// Object is as much of a COM object as sending uses.
type Object interface {
	Get(name string, args ...any) (any, error)
	Put(name string, value any) error
	Call(name string, args ...any) (any, error)
	Release()
}

func asObject(value any, err error) (Object, error) {
	if err != nil {
		return nil, err
	}
	o, ok := value.(Object)
	if !ok {
		return nil, fmt.Errorf("Outlookから思わぬ値が返りました: %T", value)
	}
	return o, nil
}

type outlookSession struct {
	app, namespace Object
	leave          func()
}

// newOutlookSession takes over app and releases it, at the latest on Close.
func newOutlookSession(app Object) (*outlookSession, error) {
	s := &outlookSession{app: app, leave: func() {}}
	if err := s.start(); err != nil {
		s.Close()
		return nil, fmt.Errorf("Outlookを使えません: %w", err)
	}
	return s, nil
}

func (s *outlookSession) start() (err error) {
	if s.namespace, err = asObject(s.app.Call("GetNamespace", "MAPI")); err != nil {
		return err
	}
	// An Outlook started for us closes again when we let go of it, and the mail
	// would wait in the outbox. With a window it stays until the mail has gone.
	explorers, err := asObject(s.app.Get("Explorers"))
	if err != nil {
		return err
	}
	defer explorers.Release()
	windows, err := explorers.Get("Count")
	if err != nil || windows != int32(0) {
		return err
	}
	inbox, err := asObject(s.namespace.Call("GetDefaultFolder", olFolderInbox))
	if err != nil {
		return err
	}
	defer inbox.Release()
	_, err = inbox.Call("Display")
	return err
}

// Send hands the mail to Outlook, which sends it from its default account.
func (s *outlookSession) Send(m Message) error {
	item, err := asObject(s.app.Call("CreateItem", olMailItem))
	if err != nil {
		return err
	}
	defer item.Release()
	body := strings.ReplaceAll(m.Body, "\n", "\r\n")
	for _, field := range [][2]string{{"To", m.To}, {"Subject", m.Subject}, {"Body", body}} {
		if err := item.Put(field[0], field[1]); err != nil {
			return err
		}
	}
	_, err = item.Call("Send")
	return err
}

func (s *outlookSession) Close() {
	if s.namespace != nil {
		s.namespace.Release()
	}
	s.app.Release()
	s.leave()
}

// enterCOM ties this goroutine to its thread, as COM requires, until leave.
func enterCOM() (leave func(), err error) {
	runtime.LockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		var started *ole.OleError
		// Code 1 (S_FALSE) means it was already done on this thread.
		if !errors.As(err, &started) || started.Code() != 1 {
			runtime.UnlockOSThread()
			return nil, fmt.Errorf("Windowsの部品を使えません: %w", err)
		}
	}
	return func() {
		ole.CoUninitialize()
		runtime.UnlockOSThread()
	}, nil
}

type comObject struct{ dispatch *ole.IDispatch }

func createObject(program string) (Object, error) {
	unknown, err := oleutil.CreateObject(program)
	if err != nil {
		return nil, err
	}
	defer unknown.Release()
	dispatch, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return nil, err
	}
	return comObject{dispatch}, nil
}

func (o comObject) Get(name string, args ...any) (any, error) {
	return result(oleutil.GetProperty(o.dispatch, name, args...))
}

func (o comObject) Call(name string, args ...any) (any, error) {
	return result(oleutil.CallMethod(o.dispatch, name, args...))
}

func (o comObject) Put(name string, value any) error {
	_, err := result(oleutil.PutProperty(o.dispatch, name, value))
	return err
}

func (o comObject) Release() { o.dispatch.Release() }

// result turns what COM returned into Go. An object keeps the reference that
// came with it.
func result(v *ole.VARIANT, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	if dispatch := v.ToIDispatch(); dispatch != nil {
		return comObject{dispatch}, nil
	}
	defer v.Clear()
	return v.Value(), nil
}
