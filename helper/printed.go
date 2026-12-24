package main

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Only an explicit lookup reaches this path. Never scan a book on a keystroke.
type printedResult struct {
	Book      int64  `json:"book,omitempty"`
	Line      int    `json:"line"`
	Ref       string `json:"ref,omitempty"`
	Ambiguous bool   `json:"ambiguous,omitempty"`
}

var placeSuffix = regexp.MustCompile(`^[א-ת0-9 ,"׳״':.]+$`)

// The canonical tokenizer expands sides on an unquoted daf. Preserve the side
// when a printed or typed numeral uses Hebrew or ASCII quotation marks.
var quotedDaf = regexp.MustCompile(`([א-ת]{1,2})["״׳']([א-ת])([.:])([, ]|$)`)

func cleanPrinted(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if isPoint(r) && r != '־' || r == '\u200e' || r == '\u200f' {
			return -1
		}
		return r
	}, s)), " ")
}

// Compare locator tokens, never just a prefix. A range is not a single citation.
func printedKey(s string) string {
	if !placeSuffix.MatchString(s) {
		return ""
	}
	tokens := refTokens(quotedDaf.ReplaceAllString(s, "$1$2$3$4"))
	if len(tokens) == 0 || len(tokens) > 4 {
		return ""
	}
	for i, t := range tokens {
		if n, err := strconv.Atoi(t); err == nil {
			if n <= 0 || n > 9999 {
				return ""
			}
			tokens[i] = heb(n)
		} else if gem(t) == 0 {
			return ""
		}
	}
	return strings.Join(tokens, " ")
}

func linePlace(reference, title string) string {
	if reference == title {
		return ""
	}
	if rest, ok := strings.CutPrefix(reference, title); ok && (strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, ",")) {
		return printedKey(rest)
	}
	// A few older catalogues omit the book name in heRef, or use different punctuation.
	if key := printedKey(reference); key != "" {
		return key
	}
	if strings.ContainsAny(reference, "-–־;()[]") {
		return ""
	}
	a, b := refTokens(reference), refTokens(title)
	if len(b) == 0 || len(a) <= len(b) || !slices.Equal(a[:len(b)], b) {
		return ""
	}
	return printedKey(strings.Join(a[len(b):], " "))
}

func (l *library) printed(query string) (printedResult, error) {
	var empty printedResult
	if utf8.RuneCountInString(query) > 140 {
		return empty, nil
	}
	query = cleanPrinted(query)
	words := strings.Fields(query)
	if len(words) < 2 || len(words) > 18 || strings.ContainsAny(query, "-–־;()[]") {
		return empty, nil
	}
	// Prefer the longest literal title. A duplicated edition is never inferred.
	candidates := make(map[string]int)
	for i := 1; i <= len(words); i++ {
		candidates[strings.TrimSuffix(strings.Join(words[:i], " "), ",")] = i
	}
	var id int64
	var title string
	best, count := 0, 0
	for _, item := range l.catalog {
		i := candidates[item.Title]
		if i == 0 || i < best {
			continue
		}
		if i > best {
			best, count, title, id = i, 0, item.Title, item.Book
		}
		count++
	}
	if best == 0 || best == len(words) {
		return empty, nil
	}
	key := printedKey(strings.Join(words[best:], " "))
	if key == "" {
		return empty, nil
	}
	if count != 1 {
		return printedResult{Ambiguous: true}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := l.db.QueryContext(ctx, "select lineIndex,heRef from line where bookId=? and heRef is not null", id)
	if err != nil {
		return empty, err
	}
	defer rows.Close()
	var hit printedResult
	for rows.Next() {
		var index int
		var ref string
		if err := rows.Scan(&index, &ref); err != nil {
			return empty, err
		}
		if linePlace(cleanPrinted(ref), title) != key {
			continue
		}
		if hit.Ref != "" {
			return printedResult{Ambiguous: true}, nil
		}
		hit = printedResult{Book: id, Line: index, Ref: ref}
	}
	if ctx.Err() != nil {
		return empty, errors.New("האיתור המשלים ארך זמן רב מדי. נסו לבחור את המקום בתוכן העניינים.")
	}
	if err := rows.Err(); err != nil {
		return empty, err
	}
	return hit, nil
}
