// The tests are in tests/reminder, outside this package. These let them reach
// what they need; the program itself does not call them.

package reminder

// NewOutlookSessionForTest drives app as if it were Outlook.
func NewOutlookSessionForTest(app Object) (Session, error) {
	s, err := newOutlookSession(app)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func EnterCOMForTest() (leave func(), err error)         { return enterCOM() }
func CreateObjectForTest(program string) (Object, error) { return createObject(program) }
