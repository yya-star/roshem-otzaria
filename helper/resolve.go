package main

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf16"
)

// Match the exported catalog patterns against normalized titles, without SQL LIKE wildcards.
func titleFits(title, spec string) bool {
	for i, part := range strings.Split(spec, "%") {
		pos := strings.Index(title, part)
		if pos < 0 || i == 0 && pos != 0 {
			return false
		}
		title = title[pos+len(part):]
	}
	return title == "" || strings.HasSuffix(spec, "%")
}
func (l *library) resolve(c candidate) (located, bool) {
	if l == nil || len(c.nums) == 0 {
		return located{}, false
	}
	if c.comment != "" {
		base := c
		base.comment = ""
		at, ok := l.resolve(base)
		if !ok {
			return located{}, false
		}
		return l.linkedLine(at, c.comment)
	}
	if c.title != "" {
		words := normWords(c.title)
		for _, m := range l.names.matches(words) {
			if m.n == len(words) && m.prefix == 0 {
				if loc, ok := l.pick(m.e, place{nums: c.nums}); ok {
					return loc, true
				}
			}
		}
	}
	if len(c.specs) == 0 {
		return located{}, false
	}
	var specs []string
	for _, spec := range c.specs {
		if strings.Contains(spec, "{p}") && c.part == "" || strings.Contains(spec, "{t}") && c.tractate == "" {
			continue
		}
		specs = append(specs, searchKey(strings.NewReplacer("{p}", c.part, "{t}", c.tractate).Replace(spec)))
	}
	if len(specs) == 0 {
		return located{}, false
	}
	ids := l.matchCatalog(specs)
	if len(ids) == 0 || len(ids) > 8 {
		return located{}, false
	}
	return l.pick(&nameEntry{books: ids}, place{nums: c.nums})
}

// Only catalogue patterns are cached. The catalogue is immutable for this
// library instance. Never cache a paragraph, a DB failure or a resolved line.
func (l *library) matchCatalog(specs []string) []int64 {
	key := strings.Join(specs, "\x00")
	l.mu.Lock()
	cached, ok := l.patternBooks[key]
	l.mu.Unlock()
	if ok {
		return cached
	}
	var ids []int64
	for _, item := range l.catalog {
		title := item.normal
		for _, spec := range specs {
			if titleFits(title, spec) {
				ids = append(ids, item.Book)
				break
			}
		}
		if len(ids) > 8 {
			break
		}
	}
	l.mu.Lock()
	if l.patternBooks == nil {
		l.patternBooks = make(map[string][]int64)
	}
	if len(l.patternBooks) < 512 {
		l.patternBooks[key] = ids
	}
	l.mu.Unlock()
	return ids
}

// For a cited commentary, require a single actual line link, never substitute its base work.
func (l *library) linkedLine(at located, id string) (located, bool) {
	specs := rules.Titles["RISHON_TITLES"][id]
	if len(specs) == 0 {
		return located{}, false
	}
	rows, err := l.db.Query("select distinct comm,idx from ("+l.commentLinks()+")", at.book, at.line, at.line+1, at.book, at.line, at.line+1)
	if err != nil {
		return located{}, false
	}
	defer rows.Close()
	var match located
	for rows.Next() {
		var book int64
		var n int
		if rows.Scan(&book, &n) != nil {
			return located{}, false
		}
		for _, spec := range specs {
			if titleFits(searchKey(l.books[book].Title), searchKey(spec)) {
				if match.book != 0 {
					return located{}, false
				}
				match = located{book: book, line: n}
				break
			}
		}
	}
	if rows.Err() != nil || match.book == 0 {
		return located{}, false
	}
	rows.Close()
	match.ref = l.heRef(match.book, match.line)
	return match, match.ref != ""
}

func (p *paragraph) result(c candidate, l *library, known []found) found {
	a, b := p.pos[c.start], p.pos[c.end]
	label := string(utf16.Decode(p.raw[a:b]))
	r := found{Start: a, End: b, Label: label, Ref: label, Pending: true, Context: c.contextual}
	// Preserve a full match made by the 1.1 scanner, including book aliases from this installation.
	for _, old := range known {
		if old.Start >= a && old.Start <= a+3 && old.End <= b && b-old.End <= 1 && c.comment == "" && !c.contextual && c.kind != "daf" {
			old.Label = label
			old.End = b
			return old
		}
	}
	if hit, ok := l.resolve(c); ok {
		r.Book, r.Line, r.Ref, r.Title = hit.book, hit.line, hit.ref, l.books[hit.book].Title
		r.Pending = false
	}
	return r
}

func (l *library) inspect(s string) []found {
	p := normalizeParagraph(s)
	if len(p.text) < 2 {
		return nil
	}
	var known []found
	if l != nil {
		known = l.scan(s)
	}
	var out []found
	for _, c := range p.recognize() {
		r := p.result(c, l, known)
		if len(out) > 0 && r.Start < out[len(out)-1].End {
			continue
		}
		out = append(out, r)
	}
	for _, k := range known {
		overlaps := false
		for i, r := range out {
			if k.Start >= r.End || k.End <= r.Start {
				continue
			}
			overlaps = true
			if k.Start <= r.Start && k.End > r.End && (i+1 == len(out) || k.End <= out[i+1].Start) {
				out[i] = k
			}
			break
		}
		if !overlaps {
			out = append(out, k)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	// An ibid attached to an unverified reference must not inherit an earlier successful hit.
	for i := range out {
		r := &out[i]
		if r.Label == "" {
			r.Label = string(utf16.Decode(p.raw[r.Start:r.End]))
		}
		if i > 0 && isIbid(r.Label) && r.Start-out[i-1].End <= 240 {
			prev := out[i-1]
			r.Book, r.Line, r.Ref, r.Title, r.Pending, r.Context = prev.Book, prev.Line, prev.Ref, prev.Title, prev.Pending, true
		}
	}
	return out
}
func isIbid(s string) bool {
	return slices.Contains([]string{"שם", "עיין שם", "עיש", "עייש"}, searchKey(s))
}
