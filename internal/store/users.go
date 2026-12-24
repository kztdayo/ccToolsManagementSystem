package store

import (
	"strings"

	"cctools/internal/userdb"
)

// Directory is the user list of ccgateman. It is only ever read.
type Directory interface {
	ByCard(card string) (userdb.Person, bool, error)
	ByStudentNo(no string) (userdb.Person, bool, error)
}

// User is a borrower. The row in the users table is this system's own copy of
// the ID and name, so that a loan still shows who has the tool after the list in
// ccgateman changes.
type User struct {
	ID        int64  `json:"id"`
	StudentNo string `json:"studentNo"`
	Name      string `json:"name"`
}

// remember keeps the copy of a borrower. The card ID is kept only for someone
// who has no student number.
func (s *Store) remember(p userdb.Person) (User, error) {
	column, value := "student_no", strings.ToUpper(p.StudentNo)
	u := User{StudentNo: value, Name: p.Name}
	if value == "" {
		column, value = "card_no", strings.ToUpper(p.CardID)
	}
	err := s.db.QueryRow(`INSERT INTO users (`+column+`, name, role) VALUES (?, ?, 'user')
		ON CONFLICT(`+column+`) DO UPDATE SET name = excluded.name
		RETURNING id`, value, p.Name).Scan(&u.ID)
	return u, err
}

func (s *Store) lookedUp(p userdb.Person, ok bool, err error) (User, bool, error) {
	if err != nil || !ok {
		return User{}, false, err
	}
	u, err := s.remember(p)
	return u, err == nil, err
}

// UserByCard looks a borrower up by the data read from their card.
func (s *Store) UserByCard(card string) (User, bool, error) {
	return s.lookedUp(s.Directory.ByCard(card))
}

// UserByStudentNo looks a borrower up by a student number typed by hand.
func (s *Store) UserByStudentNo(no string) (User, bool, error) {
	return s.lookedUp(s.Directory.ByStudentNo(no))
}
