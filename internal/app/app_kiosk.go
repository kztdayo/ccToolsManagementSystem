package app

import (
	"errors"

	"cctools/internal/store"
)

// ScanIdle handles input on the waiting screen.
func (a *App) ScanIdle(input string) (store.ScanResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.kiosk(); err != nil {
		return store.ScanResult{}, err
	}
	r, err := a.st.ScanIdle(input)
	if err == nil && r.Kind == store.ScanReturned {
		a.undoLoan, a.undoStatus = r.Loan.ID, r.PrevStatus
	}
	return r, err
}

// ScanBorrow handles input on the borrow screen.
func (a *App) ScanBorrow(input string) (store.ScanResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.kiosk(); err != nil {
		return store.ScanResult{}, err
	}
	return a.st.ScanBorrow(input)
}

// LoginStudent accepts a registered student number typed by hand.
func (a *App) LoginStudent(no string) (store.User, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.kiosk(); err != nil {
		return store.User{}, err
	}
	u, ok, err := a.st.UserByStudentNo(no)
	if err == nil && !ok {
		err = errors.New("登録されていない学生番号です")
	}
	return u, err
}

// Borrow lends the listed units. manual marks a hand-typed student number.
func (a *App) Borrow(codes []string, userID int64, manual bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.kiosk(); err != nil {
		return err
	}
	method := store.MethodCard
	if manual {
		method = store.MethodManual
	}
	if err := a.st.Borrow(codes, userID, method); err != nil {
		return err
	}
	a.undoLoan = 0
	return nil
}

// ReturnBy is the date by which what is borrowed today has to come back.
func (a *App) ReturnBy() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.kiosk(); err != nil {
		return "", err
	}
	return a.st.ReturnBy()
}

// CodelessTools lists the tools without a label, with photos.
func (a *App) CodelessTools() ([]store.CodelessTool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.kiosk(); err != nil {
		return nil, err
	}
	list, err := a.st.CodelessTools()
	if err != nil {
		return nil, err
	}
	items, err := a.st.Items()
	if err != nil {
		return nil, err
	}
	// A tile shows the first unit of the tool that has a picture.
	folder := a.photos()
	for i := range list {
		for _, it := range items {
			if it.ToolID != list[i].Tool.ID {
				continue
			}
			if url := folder.URL(it.JAN); url != "" {
				list[i].Tool.Photo = url
				break
			}
		}
	}
	return list, nil
}

// PickUnit chooses a free unit of a tool without a label.
func (a *App) PickUnit(toolID int64, exclude []string) (store.Item, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.kiosk(); err != nil {
		return store.Item{}, err
	}
	return a.st.PickStock(toolID, exclude)
}

// ReturnCodeless returns a tool without a label, chosen by the borrower's name.
func (a *App) ReturnCodeless(loanID int64) (store.Loan, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.kiosk(); err != nil {
		return store.Loan{}, err
	}
	list, err := a.st.CodelessTools()
	if err != nil {
		return store.Loan{}, err
	}
	for _, t := range list {
		for _, l := range t.Loans {
			if l.ID != loanID {
				continue
			}
			loan, prev, err := a.st.ReturnLoan(loanID)
			if err == nil {
				a.undoLoan, a.undoStatus = loanID, prev
			}
			return loan, err
		}
	}
	return store.Loan{}, errors.New("貸出中ではありません")
}

// UndoReturn takes back the last return, for a wrong scan or press.
func (a *App) UndoReturn(loanID int64) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.kiosk(); err != nil {
		return err
	}
	if loanID == 0 || loanID != a.undoLoan {
		return errors.New("この返却は取り消せません")
	}
	if err := a.st.UndoReturn(loanID, a.undoStatus); err != nil {
		return err
	}
	a.undoLoan = 0
	return nil
}
