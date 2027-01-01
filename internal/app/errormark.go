package app

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/internal/driver"
)

// errorSpan returns the bytes of sql to mark for an error at position, which counts the characters of sql from 1, as a database does.
// It is the word that starts there, or the one character where no word does.
// Past the end of sql, where a database places what is missing, it is the last word.
// ok is false where position is 0, which is an error without a place, or sql has nothing to mark.
func errorSpan(sql string, position int) (start, end int, ok bool) {
	if position <= 0 {
		return 0, 0, false
	}
	for range position - 1 {
		_, size := utf8.DecodeRuneInString(sql[start:])
		if size == 0 {
			break
		}
		start += size
	}
	if rest := strings.TrimRightFunc(sql[start:], unicode.IsSpace); rest == "" {
		end = len(strings.TrimRightFunc(sql, unicode.IsSpace))
		if end == 0 {
			return 0, 0, false
		}
		start = end
		for start > 0 {
			r, size := utf8.DecodeLastRuneInString(sql[:start])
			if !wordRune(r) {
				break
			}
			start -= size
		}
		if start == end {
			_, size := utf8.DecodeLastRuneInString(sql[:end])
			start -= size
		}
		return start, end, true
	}
	r, size := utf8.DecodeRuneInString(sql[start:])
	end = start + size
	if !wordRune(r) {
		return start, end, true
	}
	for end < len(sql) {
		r, size := utf8.DecodeRuneInString(sql[end:])
		if !wordRune(r) {
			break
		}
		end += size
	}
	return start, end, true
}

func wordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// markError underlines in the editor where err, of a run of sql, says it is.
// from is where sql started in the text of the editor at version, the text the run was started from.
// A text changed since is left unmarked, as the place is of the text that ran.
func (p *QueryPane) markError(err error, sql string, from int, version uint64) {
	e, ok := errors.AsType[*driver.Error](err)
	if !ok || p.editor.Buffer.Version() != version {
		return
	}
	start, end, ok := errorSpan(sql, e.Position)
	if !ok {
		return
	}
	p.editor.SetDiagnostics(version, []editor.Diagnostic{{Start: from + start, End: from + end, Severity: editor.SeverityError, Message: e.Message}})
	p.failed.marked, p.failed.version = true, version
}

// clearError takes the mark of an error away.
func (p *QueryPane) clearError() {
	if p.failed.marked {
		p.failed.marked = false
		p.editor.SetDiagnostics(p.editor.Buffer.Version(), nil)
	}
}
