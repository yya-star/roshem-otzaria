package main

import "strings"

// Each listed rule contains a mandatory, top-level group of literal aliases.
// They are derived from the same embedded grammar as the matcher. If the form
// changes, fall back to the original expression, never an approximate match.
var requiredGroup = map[string]string{
	"BOOK": "n", "RE_COMM": "c", "RE_COMM2": "c", "RE_COMM_SIM": "c",
	"RE_SIM_BOOK": "c", "RE_TNK": "b", "RE_GEM": "t",
	"RE_MSHC": "r", "RE_YERC": "r", "RE_YER": "t", "RE_RISH": "r",
	"RE_RMB1": "n", "RE_RMB2": "n", "RE_RMB3": "n", "RE_TUR": "w",
	"RE_SA": "core", "RE_TH": "n",
}

func requiredLiterals(pattern, name string) []string {
	if name == "" {
		return nil
	}
	open := "(?<" + name + ">"
	pos := strings.Index(pattern, open)
	if pos < 0 {
		return nil
	}
	// A nested group or a top-level alternative can bypass the group itself.
	depth := 0
	escaped, inClass := false, false
	for i, c := range pattern {
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		if inClass {
			if c == ']' {
				inClass = false
			}
			continue
		}
		if i == pos && depth != 0 {
			return nil
		}
		switch c {
		case '[':
			inClass = true
		case '(':
			depth++
		case ')':
			depth--
		case '|':
			if depth == 0 {
				return nil
			}
		}
	}
	body, tail, ok := strings.Cut(pattern[pos+len(open):], ")")
	if !ok || !strings.HasPrefix(tail, "(?!") {
		return nil
	}
	words := strings.Split(body, "|")
	unescape := strings.NewReplacer(`\ `, " ", `\"`, `"`, `\'`, "'")
	for i, w := range words {
		w = unescape.Replace(w)
		if w == "" {
			return nil
		}
		for _, r := range w {
			if !isHeb(r) && r != ' ' && !isQuote(r) {
				return nil
			}
		}
		words[i] = w
	}
	return words
}
func (g *grammar) possible(rule, text string) bool {
	words := g.literals[rule]
	if len(words) == 0 {
		return true
	}
	for _, word := range words {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}
