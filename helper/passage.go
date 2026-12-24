package main

// לשון המקור: הסעיף (כותרת בתוכן העניינים) שבו נמצאת השורה, והמפרשים שמקושרים אליו

import (
	"database/sql"
	"sort"
	"strings"
)

const maxSection = 400

type lineOut struct {
	Index int    `json:"index"`
	Ref   string `json:"ref,omitempty"`
	HTML  string `json:"html"`
}

type commentator struct {
	Book  int64  `json:"book"`
	Title string `json:"title"`
	Count int    `json:"count"`
}

type passage struct {
	Book       int64         `json:"book"`
	Title      string        `json:"title"`
	Heading    string        `json:"heading"`
	Focus      int           `json:"focus"`
	Lines      []lineOut     `json:"lines"`
	Commentary []commentator `json:"commentary"`
	PrevLine   *int          `json:"prev,omitempty"`
	NextLine   *int          `json:"next,omitempty"`
}

// section: טווח השורות של הכותרת העמוקה ביותר שמכילה את השורה (עד maxSection שורות)
func (l *library) section(book int64, line int) (from, to int, heading string, prev, next *int) {
	toc := l.toc(book)
	total := 0
	l.db.QueryRow("select coalesce(max(lineIndex),0)+1 from line where bookId=?", book).Scan(&total)
	from, to = max(0, line-20), min(total, line+40)
	best := -1
	for i, e := range toc {
		if e.line > line {
			break
		}
		end := total
		for j := i + 1; j < len(toc); j++ {
			if toc[j].level <= e.level {
				end = toc[j].line
				break
			}
		}
		if end > line && end-e.line <= maxSection {
			if best < 0 || e.level >= toc[best].level {
				best = i
				from, to = e.line, end
			}
		}
	}
	if best < 0 {
		// Books without headings and unusually long sections are still navigable.
		if from > 0 {
			n := max(0, from-40)
			prev = &n
		}
		if to < total {
			n := to
			next = &n
		}
	}
	if best >= 0 {
		var path []string
		lvl := toc[best].level
		path = append(path, toc[best].text)
		for i := best - 1; i >= 0 && lvl > 1; i-- {
			if toc[i].level < lvl && toc[i].level >= 1 {
				path = append([]string{toc[i].text}, path...)
				lvl = toc[i].level
			}
		}
		heading = strings.Join(path, " · ")
		// At a chapter boundary use the preceding/following branch, as in the flat Ktavya reader.
		for i := best - 1; i >= 0; i-- {
			if toc[i].line < from {
				n := toc[i].line
				prev = &n
				break
			}
		}
		if to < total {
			n := to
			next = &n
		}
		// Prefer headings at the same level within the current branch.
		for i := best - 1; i >= 0; i-- {
			if toc[i].line == from {
				continue
			}
			if toc[i].level == toc[best].level {
				p := toc[i].line
				prev = &p
				break
			}
			if toc[i].level < toc[best].level {
				break
			}
		}
		for i := best + 1; i < len(toc); i++ {
			if toc[i].line == from {
				continue
			}
			if toc[i].level == toc[best].level {
				n := toc[i].line
				next = &n
				break
			}
			if toc[i].level < toc[best].level {
				break
			}
		}
	}
	return
}

func (l *library) linesBetween(book int64, from, to int) ([]int64, []lineOut, error) {
	rows, err := l.db.Query("select id, lineIndex, heRef from line where bookId=? and lineIndex>=? and lineIndex<? order by lineIndex", book, from, to)
	if err != nil {
		return nil, nil, err
	}
	var ids []int64
	var out []lineOut
	for rows.Next() {
		var id int64
		var o lineOut
		var ref sql.NullString
		if rows.Scan(&id, &o.Index, &ref) == nil {
			o.Ref = ref.String
			ids = append(ids, id)
			out = append(out, o)
		}
	}
	rows.Close()
	texts, err := l.lineTexts(ids)
	if err != nil {
		return nil, nil, err
	}
	for i := range out {
		out[i].HTML = texts[ids[i]]
	}
	return ids, out, nil
}

func (l *library) commentaryTypes() string {
	return "(select id from connection_type where name in ('COMMENTARY','SUPER_COMMENTARY'))"
}

func (l *library) open(book int64, line int) (*passage, error) {
	b, ok := l.books[book]
	if !ok {
		return nil, errNotFound
	}
	from, to, heading, prev, next := l.section(book, line)
	ids, lines, err := l.linesBetween(book, from, to)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, errNotFound
	}
	p := &passage{Book: book, Title: b.Title, Heading: heading, Focus: line, Lines: lines, PrevLine: prev, NextLine: next}
	if len(ids) == 0 {
		return p, nil
	}

	// Resolve both directions. A reciprocal pair describes a single comment.
	rows, err := l.db.Query(`select comm, count(*) from (`+l.commentLinks()+`) group by comm`,
		book, from, to, book, from, to)
	if err == nil {
		for rows.Next() {
			var c commentator
			if rows.Scan(&c.Book, &c.Count) == nil {
				if info, ok := l.books[c.Book]; ok {
					c.Title = info.Title
					p.Commentary = append(p.Commentary, c)
				}
			}
		}
		rows.Close()
	}
	order := map[int64]int{}
	if rows, err := l.db.Query("select commentatorBookId, position from default_commentator where bookId=?", book); err == nil {
		for rows.Next() {
			var id int64
			var pos int
			if rows.Scan(&id, &pos) == nil {
				order[id] = pos + 1
			}
		}
		rows.Close()
	}
	sort.SliceStable(p.Commentary, func(i, j int) bool {
		a, c := p.Commentary[i], p.Commentary[j]
		oa, oc := order[a.Book], order[c.Book]
		if (oa > 0) != (oc > 0) {
			return oa > 0
		}
		if oa != oc {
			return oa < oc
		}
		if l.books[a.Book].Order != l.books[c.Book].Order {
			return l.books[a.Book].Order < l.books[c.Book].Order
		}
		return a.Count > c.Count
	})
	return p, nil
}

type comment struct {
	From  int    `json:"from"` // השורה במקור
	Index int    `json:"index"`
	Ref   string `json:"ref,omitempty"`
	HTML  string `json:"html"`
}

// commentary: דברי המפרש על שורות במקור (from..to); focus – על השורה הזאת בלבד. ערך שלילי מחזיר את כל הקטע
func (l *library) commentary(book, comm int64, from, to, focus int) ([]comment, error) {
	if focus >= 0 {
		if focus < from || focus >= to {
			return []comment{}, nil
		}
		from, to = focus, focus+1
	}
	rows, err := l.db.Query("select src,id,idx from ("+l.commentLinks()+") where comm=? order by src,idx",
		book, from, to, book, from, to, comm)
	if err != nil {
		return nil, err
	}
	out := []comment{}
	var ids []int64
	seen := map[int64]bool{}
	for rows.Next() {
		var c comment
		var id int64
		if err := rows.Scan(&c.From, &id, &c.Index); err != nil {
			rows.Close()
			return nil, err
		}
		if (focus >= 0 && c.From != focus) || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, c)
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) > 300 {
		out, ids = out[:300], ids[:300]
	}
	texts, err := l.lineTexts(ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].HTML = texts[ids[i]]
		out[i].Ref = l.heRef(comm, out[i].Index)
	}
	return out, nil
}

// Treat a linked work as a commentary only when it is not a base book.
// This keeps the primary work out of its commentator's list of explanations.
func (l *library) commentLinks() string {
	return `select s.lineIndex as src, t.id as id, t.lineIndex as idx, t.bookId as comm
        from line s join link k on k.sourceLineId=s.id join line t on k.targetLineId=t.id
        join book b on b.id=t.bookId
        where s.bookId=? and s.lineIndex>=? and s.lineIndex<? and coalesce(b.isBaseBook,0)=0 and k.connectionTypeId in ` + l.commentaryTypes() +
		` union select s.lineIndex,t.id,t.lineIndex,t.bookId
        from line s join link k on k.targetLineId=s.id join line t on k.sourceLineId=t.id
        join book b on b.id=t.bookId
        where s.bookId=? and s.lineIndex>=? and s.lineIndex<? and coalesce(b.isBaseBook,0)=0 and k.connectionTypeId in ` + l.commentaryTypes()
}
