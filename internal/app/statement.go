package app

import (
	"strings"

	"github.com/v420v/pixelrow/internal/driver"
)

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// statementAt returns the statement the caret is in, of all, the statements of sql. A caret between two statements is in the one before it
// when it is on that statement's last line, as just after its semicolon, and in the one after it otherwise.
func statementAt(all []driver.Span, sql string, caret int) (driver.Span, bool) {
	for i, s := range all {
		if caret <= s.End || i == len(all)-1 {
			return s, true
		}
		if caret < all[i+1].Start && !strings.Contains(sql[s.End:caret], "\n") {
			return s, true
		}
	}
	return driver.Span{}, false
}
