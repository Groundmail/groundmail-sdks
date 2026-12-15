package groundmail

import "time"

// MailboxWaitRequestTimeout exposes the per-call wait deadline to the tests.
const MailboxWaitRequestTimeout = mailboxWaitRequestTimeout

// SetWaitForTest replaces the wait loop's clock and per-call deadline, and returns a
// function that puts them back. A nil clock keeps time.Now; a zero timeout keeps the default.
func SetWaitForTest(clock func() time.Time, requestTimeout time.Duration) (restore func()) {
	previousClock, previousTimeout := waitClock, waitRequestTimeout
	if clock != nil {
		waitClock = clock
	}
	if requestTimeout != 0 {
		waitRequestTimeout = requestTimeout
	}
	return func() { waitClock, waitRequestTimeout = previousClock, previousTimeout }
}
