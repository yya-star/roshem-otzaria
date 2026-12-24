package main

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/dlclark/regexp2"
)

//go:embed rules.json
var ruleData []byte

type grammar struct {
	literals                    map[string][]string
	Patterns                    map[string]string
	Tables                      map[string]map[string]string
	Titles                      map[string]map[string][]string
	Fields, Order               []string
	Main, Explicit              []string
	NeedsKeyword, NeedsTractate []string
	Families                    map[string][]string
	rx                          map[string]*regexp2.Regexp
}

func loadGrammar() grammar {
	var g grammar
	if err := json.Unmarshal(ruleData, &g); err != nil {
		panic(err)
	}
	g.rx = make(map[string]*regexp2.Regexp)
	g.literals = make(map[string][]string)
	for k, p := range g.Patterns {
		if k == "RE_SHAM" {
			p = `(?:` + p + `)|\[(?<x>\s*שם\s*)\]`
		}

		if strings.HasPrefix(k, "CONT_") || strings.HasPrefix(k, "FIELD_") || k == "SEP" || k == "QUOTED" || k == "RE_AND_SIM" {
			p = `\G` + p
		}
		rx, err := regexp2.Compile(p, 0)
		if err != nil {
			panic(k + ": " + err.Error())
		}
		rx.MatchTimeout = 100 * time.Millisecond
		g.rx[k] = rx
		g.literals[k] = requiredLiterals(p, requiredGroup[k])
	}
	g.Patterns = nil
	return g
}

var rules = loadGrammar()

// Every range is a half-open interval. Match positions are runes, editor positions UTF-16.
type paragraph struct {
	normalized string
	raw        []uint16
	text       []rune
	pos        []int
}

func normalizeParagraph(s string) paragraph {
	p := paragraph{raw: utf16.Encode([]rune(s))}
	offset := 0
	apostrophe := false
	for _, r := range s {
		start := offset
		offset += utf16.RuneLen(r)
		if (isPoint(r) && r != '־' && r != '׀' && r != '׃') || strings.ContainsRune("\u200b\u200c\u200d\u200e\u200f\u202a\u202b\u202c\u2066\u2067\u2068\u2069\ufeff", r) {
			continue
		}
		switch r {
		case '״', '“', '”', '„':
			r = '"'
		case '׳', '‘', '’', '`':
			r = '\''
		case '\u00a0', '\u202f':
			r = ' '
		}
		if r == '\'' && apostrophe {
			p.text[len(p.text)-1] = '"'
			continue
		}
		apostrophe = r == '\''
		p.text = append(p.text, r)
		p.pos = append(p.pos, start)
	}
	p.pos = append(p.pos, offset)
	return p
}

type match struct{ *regexp2.Match }

func (m match) get(names ...string) string {
	for _, k := range names {
		if g := m.GroupByName(k); g != nil && g.Length > 0 {
			return g.String()
		}
	}
	return ""
}
func (m match) begin(name string) int {
	if g := m.GroupByName(name); g != nil && g.Length > 0 {
		return g.Index
	}
	return m.Index
}
func (m match) end() int { return m.Index + m.Length }
func (p *paragraph) each(rule string, fn func(match)) {
	if p.normalized != "" && !rules.possible(rule, p.normalized) {
		return
	}
	rx := rules.rx[rule]
	for m, err := rx.FindRunesMatch(p.text); err == nil && m != nil; m, err = rx.FindNextMatch(m) {
		fn(match{m})
	}
}
func (p *paragraph) at(rule string, pos int) match {
	if pos >= len(p.text) {
		return match{}
	}
	m, _ := rules.rx[rule].FindRunesMatchStartingAt(p.text, pos)
	if m != nil && m.Index == pos {
		return match{m}
	}
	return match{}
}

var commonNumbers = strings.NewReplacer("שדמ", "שמד", "רחצ", "רצח", "ער", "רע", "דש", "שד")

func numeral(s string) string {
	if n, e := strconv.Atoi(s); e == nil && n > 0 && n <= 9999 {
		return heb(n)
	}
	plain := punctuation.Replace(s)
	if n := gem(plain); n > 0 && heb(n) == plain {
		return plain
	}
	alt := commonNumbers.Replace(plain)
	if n := gem(alt); n > 0 && heb(n) == alt {
		return alt
	}
	return ""
}

type candidate struct {
	start, end                           int
	kind, title, part, tractate, comment string
	specs                                []string
	nums                                 []string
	contextual                           bool
}

func (c *candidate) numbers(items ...string) bool {
	for _, s := range items {
		n := numeral(s)
		if n == "" {
			return false
		}
		c.nums = append(c.nums, n)
	}
	return true
}
func (c candidate) continuation(a, b int) candidate {
	c.start, c.end, c.contextual = a, b, true
	c.nums = slices.Clone(c.nums)
	return c
}
func partName(s string) string { return rules.Tables["parts"][rules.Tables["PARTS"][s]] }
func (c *candidate) use(list, id string) {
	c.specs = rules.Titles[list][id]
}
func (c *candidate) side(m match) {
	side := m.get("a1", "a2", "a3")
	if side == ":" || side == "ב" {
		c.nums = append(c.nums, "ב")
	} else if side != "" {
		c.nums = append(c.nums, "א")
	}
}
