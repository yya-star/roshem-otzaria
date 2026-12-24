package main

// זיהוי מראי מקומות בטקסט: שם ספר (names.go) ואחריו מקום – מספרים עבריים תקינים, עם מילות מקום או בלעדיהן.
// מראה מקום נחשב רק אם המקום נמצא במאגר (locate.go). המיקומים ביחידות UTF-16, כמו ב־JS.

import (
	"strings"
	"unicode/utf16"
)

type token struct {
	text       string // מנורמל: גרשיים אחידים, בלי ניקוד
	start, end int    // UTF-16
	kind       byte   // 'w' מילה, 'n' ספרות, 'p' סימן פיסוק
}

func isWordRune(r rune) bool { return isHeb(r) }

// tokenize: מילים עבריות (כולל גרש וגרשיים בתוכן ובסופן), מספרים וסימני פיסוק
func tokenize(s string) []token {
	rs := []rune(s)
	pos := make([]int, len(rs)+1) // מיקום UTF-16 של כל תו
	for i, r := range rs {
		pos[i+1] = pos[i] + len(utf16.Encode([]rune{r}))
	}
	norm := func(r rune) rune {
		switch r {
		case '״', '”', '“', '„':
			return '"'
		case '׳', '‘', '’', '`':
			return '\''
		}
		return r
	}
	var out []token
	for i := 0; i < len(rs); {
		r := norm(rs[i])
		switch {
		case isWordRune(r):
			var b strings.Builder
			j := i
			for j < len(rs) {
				c := norm(rs[j])
				if isWordRune(c) {
					b.WriteRune(c)
				} else if isPoint(c) && c != '־' && c != 0x05C3 && c != 0x05C0 {
					// ניקוד וטעמים – לא חלק מהמילה
				} else if (c == '"' || c == '\'') && b.Len() > 0 {
					// גרש בתוך מילה, או בסופה (סי', ה')
					if j+1 < len(rs) && isWordRune(rs[j+1]) {
						b.WriteRune(c)
					} else if c == '\'' {
						b.WriteRune(c)
						j++
						break
					} else {
						break
					}
				} else {
					break
				}
				j++
			}
			out = append(out, token{b.String(), pos[i], pos[j], 'w'})
			i = j
		case r >= '0' && r <= '9':
			j := i
			for j < len(rs) && rs[j] >= '0' && rs[j] <= '9' {
				j++
			}
			out = append(out, token{string(rs[i:j]), pos[i], pos[j], 'n'})
			i = j
		case r == ' ' || r == '\t' || r == '\n' || r == ' ' || r == '‏' || r == '‎' || r == '￼':
			i++
		default:
			out = append(out, token{string(r), pos[i], pos[i+1], 'p'})
			i++
		}
	}
	return out
}

// מילות מקום, וכמה מהן "בולעות" מספר (סימן, ס"ק וכו'): הערך – סוג המקום (לתצוגה בלבד)
var placeWords = map[string]bool{"סימן": true, "סי'": true, "סימנים": true, "סעיף": true, "סעי'": true, "ס'": true,
	"ס\"ק": true, "סק'": true, "דף": true, "ד'": true, "דפים": true, "עמוד": true, "עמ'": true, "פרק": true, "פ'": true,
	"הלכה": true, "הל'": true, "פסוק": true, "פס'": true, "משנה": true, "אות": true, "כלל": true, "מצוה": true,
	"מצות": true, "שער": true, "קטן": true, "בסימן": true, "בסי'": true, "סעיפים": true, "פרשה": true, "פסקה": true}

// numberOf: מספר במקום (אותיות בלי גרשיים, כמו במפתחות של אוצריא), או ""
func numberOf(t token) string {
	switch t.kind {
	case 'n':
		n := 0
		for _, c := range t.text {
			n = n*10 + int(c-'0')
			if n > 9999 {
				return ""
			}
		}
		return heb(n)
	case 'w':
		return numeral(t.text)
	}
	return ""
}

// compact: צורות מקוצרות – פ"א (פרק), ה"ב (הלכה), ס"ג (סעיף), סק"ג (ס"ק). רק אחרי מספר ראשון
func compact(t token) string {
	if t.kind != 'w' {
		return ""
	}
	for _, p := range []string{"סק", "פ", "ה", "ס"} {
		if strings.HasPrefix(t.text, p) {
			rest := t.text[len(p):]
			if strings.HasPrefix(rest, "\"") || (p == "סק" && strings.HasPrefix(rest, "'")) {
				if n := gem(rest); n > 0 {
					return heb(n)
				}
			}
		}
	}
	return ""
}

type place struct {
	nums []string
	alt  []string // קריאה נוספת: המספר הראשון כצורה מקוצרת (פ"א = פרק א) ולא כמספר (פ"א = 81)
	end  int      // אינדקס האסימון הבא אחרי המקום
	dot  bool     // המספר האחרון נגמר בנקודה או בנקודתיים: עמוד בדף (ב.), או סוף משפט
}

// readPlace: המקום שאחרי שם הספר (מאסימון i)
func readPlace(toks []token, i int) place {
	var p place
	for i < len(toks) && len(p.nums) < 4 {
		t := toks[i]
		switch {
		case t.kind == 'p' && (t.text == "," || (t.text == ":" && i > 0 && i+1 < len(toks) && toks[i-1].kind == 'n' && toks[i+1].kind == 'n')):
			i++
			continue
		case t.kind == 'w' && placeWords[t.text]:
			i++
			continue
		}
		var n string
		if len(p.nums) > 0 {
			n = compact(t)
		}
		if n == "" {
			n = numberOf(t)
			if len(p.nums) == 0 && (strings.HasPrefix(t.text, "פ\"") || strings.HasPrefix(t.text, "ה\"")) {
				if c := compact(t); c != "" && n != "" {
					p.alt = []string{c}
				}
			}
		}
		if n == "" {
			break
		}
		if p.alt != nil && len(p.nums) > 0 {
			p.alt = append(p.alt, n)
		}
		p.nums = append(p.nums, n)
		i++
		p.end = i
		// דף ועמוד: ב. / ב: (צמוד), ע"א / ע"ב, עמוד א
		if i+1 < len(toks) && t.kind == 'n' && toks[i].text == ":" && toks[i+1].kind == 'n' {
			continue
		}
		if i < len(toks) && toks[i].kind == 'p' && (toks[i].text == "." || toks[i].text == ":") && toks[i].start == t.end {
			amud := "ב"
			if toks[i].text == "." {
				amud = "א"
			}
			p.nums = append(p.nums, amud)
			if p.alt != nil {
				p.alt = append(p.alt, amud)
			}
			p.dot = true
			break
		} else if i < len(toks) && (toks[i].text == "ע\"א" || toks[i].text == "ע\"ב") {
			p.nums = append(p.nums, string([]rune(toks[i].text)[2]))
			if p.alt != nil {
				p.alt = append(p.alt, p.nums[len(p.nums)-1])
			}
			i++
			p.end = i
		}
	}
	return p
}

type found struct {
	Pending bool   `json:"pending,omitempty"`
	Context bool   `json:"context,omitempty"`
	Label   string `json:"label,omitempty"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Book    int64  `json:"book"`
	Line    int    `json:"line"`
	Ref     string `json:"ref"`   // ההפניה במאגר (heRef), לתצוגה
	Title   string `json:"title"` // שם הספר
}

// scan: כל מראי המקומות שנמצאו בטקסט
func (l *library) scan(text string) []found {
	toks := tokenize(text)
	words := make([]string, len(toks))
	for i, t := range toks {
		words[i] = t.text
	}
	var out []found
	for i := 0; i < len(toks); i++ {
		if toks[i].kind != 'w' {
			continue
		}
		// Resolve only an explicit parenthesized ibid within the same paragraph.
		if toks[i].text == "שם" && len(out) > 0 && i > 0 && i+1 < len(toks) &&
			((toks[i-1].text == "(" && toks[i+1].text == ")") || (toks[i-1].text == "[" && toks[i+1].text == "]")) {
			last := out[len(out)-1]
			if toks[i].start-last.End <= 120 {
				last.Start, last.End = toks[i].start, toks[i].end
				out = append(out, last)
				continue
			}
		}
		// שם הספר: רק מילים רצופות (בלי סימני פיסוק באמצע, חוץ מפסיק שבתוך כותרת)
		var seq []string
		var idx []int
		for j := i; j < len(toks) && len(seq) < 8; j++ {
			if toks[j].kind == 'p' {
				if toks[j].text == "," {
					continue
				}
				break
			}
			seq = append(seq, words[j])
			idx = append(idx, j)
		}
		var (
			hit    located
			p      place
			prefix int
			ok     bool
		)
		for _, m := range l.names.matches(seq) {
			p = readPlace(toks, idx[m.n-1]+1)
			if len(p.nums) == 0 {
				continue
			}
			if hit, ok = l.pick(m.e, p); ok {
				prefix = m.prefix
				break
			}
		}
		if !ok {
			continue
		}
		b := l.books[hit.book]
		// אותיות השימוש (ב, ו, ה…) לא בתוך הסימון; כולן בטווח הבסיסי של UTF-16
		out = append(out, found{Start: toks[i].start + prefix, End: toks[p.end-1].end, Book: hit.book, Line: hit.line, Ref: hit.ref, Title: b.Title})
		i = p.end - 1
	}
	return out
}

// pick: הספר מבין המועמדים שבו המקום נמצא. כותרת מדויקת – קודמת; אחרת רק אם נמצא בדיוק באחד
func (l *library) pick(e *nameEntry, p place) (located, bool) {
	var hits []located
	for k, id := range e.books {
		if k >= 8 {
			break
		}
		if loc, ok := l.locateAny(id, p); ok {
			if k == 0 && e.exact {
				return loc, true
			}
			hits = append(hits, loc)
		}
	}
	if len(hits) == 1 {
		return hits[0], true
	}
	return located{}, false
}

// locateAny: בספר שמחולק לפרקים (רמב"ם, משנה, תנ"ך) – קודם פ"א כ"פרק א"; בשאר – קודם כמספר
func (l *library) locateAny(book int64, p place) (located, bool) {
	tries := [][]string{p.nums}
	if p.alt != nil {
		if l.headsWith(book, "פרק") {
			tries = [][]string{p.alt, p.nums}
		} else {
			tries = append(tries, p.alt)
		}
	}
	// נקודה אחרי המספר: בגמרא – עמוד (ב. = עמוד א); בשאר הספרים – קודם כסוף משפט
	if p.dot {
		short := make([][]string, len(tries))
		for i, t := range tries {
			short[i] = t[:len(t)-1]
		}
		if l.headsWith(book, "דף") || isTractate(l.books[book].Title) {
			// An explicit colon must never fall back to the first side of the daf.
			if p.nums[len(p.nums)-1] == "א" {
				tries = append(tries, short...)
			}
		} else {
			tries = append(short, tries...)
		}
	}
	for _, nums := range tries {
		if loc, ok := l.locate(book, nums); ok {
			return loc, true
		}
	}
	return located{}, false
}

func isTractate(title string) bool {
	if title == "ערובין" {
		return true
	}
	for _, name := range rules.Tables["TRACTATE_IDS"] {
		if name == title {
			return true
		}
	}
	return false
}
