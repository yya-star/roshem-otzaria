package main

// איתור מקום בספר: קודם מפתח ההפניה של אוצריא (line_ref), ואחר כך תוכן העניינים (tocEntry)

import (
	"database/sql"
	"regexp"
	"slices"
	"strings"
)

type located struct {
	book int64
	line int // lineIndex
	ref  string
}

type tocEntry struct {
	line  int
	level int
	text  string
	toks  []string
	key   string
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

func plain(s string) string { return strings.TrimSpace(tagRe.ReplaceAllString(s, "")) }

func (l *library) toc(book int64) []tocEntry {
	entries, _ := l.readTOC(book)
	return entries
}

var dafHeading = strings.NewReplacer("ע״א", "עמוד א", "ע״ב", "עמוד ב", `ע"א`, "עמוד א", `ע"ב`, "עמוד ב", "״", "", `"`, "")

func (l *library) readTOC(book int64) ([]tocEntry, error) {
	l.mu.Lock()
	t, ok := l.tocs[book]
	l.mu.Unlock()
	if ok {
		return t, nil
	}
	if !l.hasContents {
		return nil, nil
	}
	rows, err := l.db.Query("select l.lineIndex, e.level, t.text from tocEntry e join tocText t on t.id=e.textId "+
		"join line l on l.id=e.lineId where e.bookId=? and l.bookId=e.bookId order by l.lineIndex, e.level", book)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e tocEntry
		if err := rows.Scan(&e.line, &e.level, &e.text); err != nil {
			return nil, err
		}
		e.text = plain(e.text)
		normalized := e.text
		if strings.HasPrefix(e.text, "דף ") {
			normalized = dafHeading.Replace(e.text)
		}
		e.toks = refTokens(normalized)
		e.key = searchKey(e.text)
		t = append(t, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	l.mu.Lock()
	l.tocs[book] = t
	l.mu.Unlock()
	return t, nil
}

func (l *library) heRef(book int64, line int) string {
	var r sql.NullString
	l.db.QueryRow("select heRef from line where bookId=? and lineIndex=?", book, line).Scan(&r)
	return r.String
}

// Duplicate index entries for the same line are harmless. Different lines are ambiguous.
func (l *library) keyLine(book int64, key string) (int, bool, bool) {
	rows, err := l.db.Query("select distinct lineIndex from line_ref where bookId=? and refKeyHash=? limit 2", book, hashKey(key))
	if err != nil {
		return 0, false, false
	}
	defer rows.Close()
	var line int
	if !rows.Next() || rows.Scan(&line) != nil {
		return 0, false, false
	}
	if rows.Next() || rows.Err() != nil {
		return 0, false, true
	}
	return line, true, false
}

// locate: nums – מספרים כאותיות (["רמב","א"], ["ב","א"] לדף ב עמוד א)
func (l *library) locate(book int64, nums []string) (located, bool) {
	toc := l.toc(book)
	at := func(li int) (located, bool) {
		ref := l.heRef(book, li)
		if ref == "" {
			ref = l.books[book].Title
			for _, e := range toc {
				if e.line == li && e.level > 0 {
					ref += ", " + e.text
					break
				}
			}
		}
		return located{book, li, ref}, true
	}
	if li, ok, ambiguous := l.keyLine(book, strings.Join(nums, " ")); ambiguous {
		return located{}, false
	} else if ok {
		return at(li)
	}
	// Resolve an exact heading before trying a daf without an amud. A subheading
	// repeated in multiple chapters must not be treated as a unique location.
	for pass := 0; pass < 2; pass++ {
		var index int
		matched := false
		for _, e := range toc {
			ok := slices.Equal(e.toks, nums)
			if pass == 1 {
				ok = len(nums) == 1 && len(e.toks) == 2 && e.toks[0] == nums[0] && e.toks[1] == "א" && strings.HasPrefix(e.text, "דף")
			}
			if ok {
				if matched && index != e.line {
					return located{}, false
				}
				matched = true
				index = e.line
			}
		}
		if matched {
			return at(index)
		}
	}
	// מקום בתוך כותרת: החלק הראשון – כותרת, השאר – בתוכה (תוכן עניינים מקונן או מפתח השורה)
	for k := len(nums) - 1; k >= 1; k-- {
		for i, e := range toc {
			if !slices.Equal(e.toks, nums[:k]) {
				continue
			}
			for j := i + 1; j < len(toc) && toc[j].level > e.level; j++ {
				if slices.Equal(toc[j].toks, nums[k:]) {
					return at(toc[j].line)
				}
			}
		}
	}
	// Some older libraries omit line_ref. Allow exact, unique printed
	// references only. Avoid creating a second in-memory index of all lines.
	title := l.books[book].Title
	flat, comma := strings.Join(nums, " "), strings.Join(nums, ", ")
	rows, err := l.db.Query("select lineIndex from line where bookId=? and heRef in (?,?,?,?) limit 2", book,
		title+" "+flat, title+", "+flat, title+" "+comma, title+", "+comma)
	if err == nil {
		var li int
		ok := rows.Next() && rows.Scan(&li) == nil && !rows.Next() && rows.Err() == nil
		rows.Close()
		if ok {
			return at(li)
		}
	}
	return located{}, false
}

// headsWith: רוב הכותרות הראשיות של הספר מתחילות במילה ("פרק" – רמב"ם, משנה, תנ"ך; "דף" – גמרא)
func (l *library) headsWith(book int64, word string) bool {
	n, hit := 0, 0
	for _, e := range l.toc(book) {
		if e.level == 1 {
			n++
			if strings.HasPrefix(e.text, word) {
				hit++
			}
		}
	}
	return n > 0 && hit*2 >= n
}
