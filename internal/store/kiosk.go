package store

import "cctools/internal/jan"

// What a scanned input turned out to be.
const (
	ScanBorrowable = "borrow"   // a unit that can be added to the borrow list
	ScanReturned   = "returned" // a unit that has just been returned
	ScanUser       = "user"     // a registered card
	ScanBlocked    = "blocked"  // understood, but not allowed now
	ScanUnknown    = "unknown"  // not registered or unreadable
)

// ScanResult tells the screen what to show.
type ScanResult struct {
	Kind       string `json:"kind"`
	Message    string `json:"message"`
	Item       *Item  `json:"item"`
	Loan       *Loan  `json:"loan"`
	User       *User  `json:"user"`
	PrevStatus string `json:"prevStatus"`
}

func blocked(message string) ScanResult { return ScanResult{Kind: ScanBlocked, Message: message} }
func unknown(message string) ScanResult { return ScanResult{Kind: ScanUnknown, Message: message} }

func unavailable(it Item) ScanResult {
	if it.Status == StatusRepair {
		return blocked(it.Name + " は修理中です。職員に知らせてください")
	}
	return blocked(it.Name + " は紛失として登録されています。職員に知らせてください")
}

func notForLoan(it Item) ScanResult {
	return blocked(it.Name + " は貸出不可です。クリエイトセンター内で使ってください")
}

func unregistered(code string) ScanResult {
	if jan.IsToolCode(code) {
		return unknown("登録されていない工具コードです")
	}
	return unknown("読み取れませんでした。工具のJANコード（13桁）を読んでください")
}

// ScanIdle handles input on the waiting screen: a unit on loan is returned at
// once, a unit on the shelf starts a borrow.
func (s *Store) ScanIdle(input string) (ScanResult, error) {
	code := jan.Normalize(input)
	it, found, err := s.Item(code)
	if err != nil {
		return ScanResult{}, err
	}
	if !found {
		// A tool code cannot be a card, so it needs no look at the user DB.
		if !jan.IsToolCode(code) {
			_, isCard, err := s.Directory.ByCard(code)
			if err != nil {
				return ScanResult{}, err
			}
			if isCard {
				return blocked("先に借りる工具のJANコードを読んでください"), nil
			}
		}
		return unregistered(code), nil
	}

	loans, err := s.loans(`WHERE l.jan = ? AND l.returned_at IS NULL`, code)
	if err != nil {
		return ScanResult{}, err
	}
	if len(loans) > 0 {
		loan, prev, err := s.ReturnLoan(loans[0].ID)
		if err != nil {
			return ScanResult{}, err
		}
		return ScanResult{Kind: ScanReturned, Loan: &loan, PrevStatus: prev}, nil
	}
	if it.Status != StatusStock {
		return unavailable(it), nil
	}
	if it.Tag == TagNoLoan {
		return notForLoan(it), nil
	}
	return ScanResult{Kind: ScanBorrowable, Item: &it}, nil
}

// ScanBorrow handles input on the borrow screen: more units, or the card.
func (s *Store) ScanBorrow(input string) (ScanResult, error) {
	code := jan.Normalize(input)
	it, found, err := s.Item(code)
	if err != nil {
		return ScanResult{}, err
	}
	if found {
		switch it.Status {
		case StatusStock:
			if it.Tag == TagNoLoan {
				return notForLoan(it), nil
			}
			return ScanResult{Kind: ScanBorrowable, Item: &it}, nil
		case StatusLoaned:
			return blocked(it.Name + " は貸出中です。返却は、この貸出を確定するか中止してから読んでください"), nil
		}
		return unavailable(it), nil
	}
	if jan.IsToolCode(code) {
		return unregistered(code), nil
	}
	user, isCard, err := s.UserByCard(code)
	if err != nil {
		return ScanResult{}, err
	}
	if isCard {
		return ScanResult{Kind: ScanUser, User: &user}, nil
	}
	return unknown("登録されていないカードです。学生番号を手入力するか、職員に知らせてください"), nil
}
