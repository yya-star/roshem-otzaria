package main

import (
	"errors"
	"sort"
	"strings"
	"unicode/utf8"
)

const pageSize = 60

type catalogItem struct {
	Book   int64  `json:"book"`
	Title  string `json:"title"`
	Line   int    `json:"line"`
	Level  int    `json:"level,omitempty"`
	normal string
	key    string
}
type catalogPage struct {
	Items []catalogItem `json:"items"`
	Total int           `json:"total"`
	// The page that was sent, when the request asked for the page around a line
	Offset int `json:"offset"`
}

var punctuation = strings.NewReplacer("\"", "", "'", "")

func searchKey(s string) string {
	s = strings.Join(normWords(s), " ")
	return strings.ToLower(punctuation.Replace(s))
}

func (l *library) indexBooks(aliases map[int64][]string) {
	for id, b := range l.books {
		l.catalog = append(l.catalog, catalogItem{Book: id, Title: b.Title, normal: searchKey(b.Title), key: searchKey(b.Title + " " + strings.Join(aliases[id], " "))})
	}
	sort.Slice(l.catalog, func(i, j int) bool {
		a, b := l.catalog[i], l.catalog[j]
		if a.Title == b.Title {
			return a.Book < b.Book
		}
		return a.Title < b.Title
	})
	// Keep alphabetical browsing. Rank partial matches like Ktavya without sorting per keystroke.
	l.ranked = append([]catalogItem(nil), l.catalog...)
	sort.SliceStable(l.ranked, func(i, j int) bool {
		a, b := l.ranked[i], l.ranked[j]
		if x, y := l.books[a.Book].Base, l.books[b.Book].Base; x != y {
			return x
		}
		return utf8.RuneCountInString(a.Title) < utf8.RuneCountInString(b.Title)
	})
}

// pageAround returns the contents page that holds the heading of the given line.
func (l *library) pageAround(book int64, line int) (catalogPage, error) {
	toc, err := l.readTOC(book)
	if err != nil {
		return catalogPage{Items: []catalogItem{}}, err
	}
	at := 0
	for i, e := range toc {
		if e.line <= line {
			at = i
		}
	}
	return l.page(book, "", at/pageSize*pageSize)
}

// Match against normalized in-memory fields. Send only the requested page to the UI.
func (l *library) page(book int64, query string, offset int) (catalogPage, error) {
	result := catalogPage{Items: []catalogItem{}, Offset: offset}
	if offset < 0 || len(query) > 10000 {
		return result, errors.New("בקשת קטלוג לא תקינה")
	}
	terms := strings.Fields(searchKey(query))
	if len(terms) > 32 {
		return result, errors.New("בחרו עד 32 מילות חיפוש")
	}
	accept := func(it catalogItem) {
		for _, term := range terms {
			if !strings.Contains(it.key, term) {
				return
			}
		}
		if result.Total >= offset && len(result.Items) < pageSize {
			result.Items = append(result.Items, it)
		}
		result.Total++
	}
	if book == 0 {
		// Keep an exact title ahead of partial title matches across page boundaries.
		queryKey := searchKey(query)
		if queryKey != "" {
			for _, it := range l.catalog {
				if it.normal == queryKey {
					accept(it)
				}
			}
		}
		source := l.catalog
		if queryKey != "" && len(l.ranked) > 0 {
			source = l.ranked
		}
		for _, it := range source {
			if queryKey == "" || it.normal != queryKey {
				accept(it)
			}
		}
	} else {
		if _, ok := l.books[book]; !ok {
			return result, errNotFound
		}
		toc, err := l.readTOC(book)
		if err != nil {
			return result, err
		}
		for _, e := range toc {
			accept(catalogItem{Book: book, Title: e.text, Line: e.line, Level: e.level, key: e.key})
		}
		if len(toc) == 0 {
			var first int
			if err := l.db.QueryRow("select lineIndex from line where bookId=? order by lineIndex limit 1", book).Scan(&first); err != nil {
				return result, errNotFound
			}
			accept(catalogItem{Book: book, Title: "תחילת הספר", Line: first, key: "תחילת הספר"})
		}
	}
	return result, nil
}
