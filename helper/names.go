package main

// שמות הספרים לזיהוי בטקסט: הכותרות וראשי התיבות של אוצריא, מנורמלים לרשימת מילים.
// שם שמתאים לכמה ספרים שומר את כולם, לפי סדר עדיפות; ההחלטה – לפי המקום (רק אם הוא נמצא באחד מהם בלבד).

import (
	"sort"
	"strings"
)

type nameEntry struct {
	words []string
	books []int64 // לפי סדר עדיפות; הראשון – כשהשם הוא בדיוק כותרת הספר
	exact bool    // השם הוא כותרת של הספר הראשון
}

type nameIndex struct {
	byFirst map[string][]*nameEntry // לפי המילה הראשונה, הארוכים קודם
}

// normWords: מילים מנורמלות (גרשיים אחידים, בלי ניקוד, פסיקים ומקפים כרווח)
func normWords(s string) []string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '״' || r == '”' || r == '“' || r == '„':
			b.WriteRune('"')
		case r == '׳' || r == '‘' || r == '’' || r == '`':
			b.WriteRune('\'')
		case isPoint(r) && r != '־':
		case r == ',' || r == '־' || r == '-' || r == '(' || r == ')' || r == '.':
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Fields(b.String())
}

// ארבעת חלקי השולחן ערוך וקיצוריהם בלי גרשיים (יוד נקרא גם כמספר, ולכן ברשימה ולא בכלל הכללי)
var saParts = map[string][]string{
	"אורח חיים": {"אוח"},
	"יורה דעה":  {"יוד"},
	"אבן העזר":  {"אהע", "אבהע"},
	"חושן משפט": {"חומ", "חשן משפט"},
}

// normalizeQuotes: גרשיים וגרש בצורה אחת (כמו normWords)
func normalizeQuotes(s string) string {
	return strings.Join(normWords(s), " ")
}

// withoutQuotes: ראשי תיבות בלי גרשיים (אוח, "רמבם הלכות שבת"), או "" כשאין כאלה או שזה מסוכן:
// כל מילה שהיו בה גרשיים – מ־3 אותיות ולא נקראת כמספר, כדי לא לתפוס מילים רגילות
func withoutQuotes(t string) string {
	words := normWords(t)
	changed := false
	for i, w := range words {
		if !strings.Contains(w, "\"") {
			continue
		}
		v := strings.ReplaceAll(w, "\"", "")
		if len([]rune(v)) < 3 || gem(v) > 0 || strings.Contains(v, "'") {
			return ""
		}
		words[i] = v
		changed = true
	}
	if !changed {
		return ""
	}
	return strings.Join(words, " ")
}

func buildNames(books map[int64]bookInfo, acronyms map[int64][]string) *nameIndex {
	type cand struct {
		id    int64
		exact bool
	}
	all := map[string][]cand{}
	add := func(name string, id int64, exact bool) {
		w := normWords(name)
		if len(w) == 0 || len([]rune(strings.Join(w, " "))) < 2 {
			return
		}
		k := strings.Join(w, " ")
		for _, c := range all[k] {
			if c.id == id {
				return
			}
		}
		all[k] = append(all[k], cand{id, exact})
	}
	for id, b := range books {
		add(b.Title, id, true)
	}
	for id, b := range books {
		switch b.Title {
		case "ערובין":
			add("עירובין", id, false)
		case "עירובין":
			add("ערובין", id, false)
		}
	}
	for id, terms := range acronyms {
		for _, t := range terms {
			add(t, id, false)
			if v := withoutQuotes(t); v != "" {
				add(v, id, false)
			}
		}
	}
	// חלק בלי שם הספר ("אורח חיים כד", "אוח כד", "יוד קפב") – כרגיל בכתיבה: השולחן ערוך של החלק
	for id, b := range books {
		for part, short := range saParts {
			if b.Title == "שולחן ערוך, "+part || b.Title == "שולחן ערוך "+part {
				quoted := map[string]string{"אורח חיים": `או"ח`, "יורה דעה": `יו"ד`, "חושן משפט": `חו"מ`, "אבן העזר": `אה"ע`}[part]
				add(quoted, id, false)
				for _, prefix := range []string{`שו"ע `, "שוע ", "שולחן ערוך "} {
					add(prefix+part, id, false)
					add(prefix+quoted, id, false)
					for _, s := range short {
						add(prefix+s, id, false)
					}
				}
				add(part, id, false)
				for _, s := range short {
					add(s, id, false)
				}
			}
		}
	}
	idx := &nameIndex{byFirst: map[string][]*nameEntry{}}
	for k, cs := range all {
		sort.Slice(cs, func(i, j int) bool {
			a, b := cs[i], cs[j]
			if a.exact != b.exact {
				return a.exact
			}
			ba, bb := books[a.id], books[b.id]
			if ba.Base != bb.Base {
				return ba.Base
			}
			if ba.Order != bb.Order {
				return ba.Order < bb.Order
			}
			return a.id < b.id
		})
		e := &nameEntry{words: strings.Split(k, " "), exact: cs[0].exact}
		for _, c := range cs {
			e.books = append(e.books, c.id)
		}
		idx.byFirst[e.words[0]] = append(idx.byFirst[e.words[0]], e)
	}
	for _, list := range idx.byFirst {
		sort.Slice(list, func(i, j int) bool { return len(list[i].words) > len(list[j].words) })
	}
	return idx
}

type nameMatch struct {
	e         *nameEntry
	n, prefix int // מספר המילים; מספר אותיות השימוש שהוסרו
}

// matches: השמות שמתחילים במילה words[0] (גם בלי אותיות השימוש), הארוך ביותר קודם לכל קריאה של המילה.
// כולם, ולא רק הראשון: "והרמבם" הוא גם "הרמבם" (שם של ספר אחר) וגם "רמבם" – המקום מכריע
func (x *nameIndex) matches(words []string) []nameMatch {
	if len(words) == 0 {
		return nil
	}
	first := words[0]
	tries := []string{first}
	for _, p := range []int{1, 2} {
		rs := []rune(first)
		if len(rs) > p+1 && strings.ContainsRune("והבכלמשד", rs[0]) && (p == 1 || strings.ContainsRune("והבכלמשד", rs[1])) {
			tries = append(tries, string(rs[p:]))
		}
	}
	var out []nameMatch
	for k, f := range tries {
		for _, e := range x.byFirst[f] {
			if len(e.words) > len(words) {
				continue
			}
			ok := true
			for i := 1; i < len(e.words); i++ {
				if e.words[i] != words[i] {
					ok = false
					break
				}
			}
			if ok {
				out = append(out, nameMatch{e, len(e.words), k})
			}
		}
	}
	return out
}

// match: ההתאמה הראשונה (הארוכה ביותר לקריאה הראשונה של המילה)
func (x *nameIndex) match(words []string) (e *nameEntry, n, prefix int) {
	if m := x.matches(words); len(m) > 0 {
		return m[0].e, m[0].n, m[0].prefix
	}
	return nil, 0, 0
}
