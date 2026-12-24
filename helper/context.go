package main

import (
	"slices"
	"strings"
)

// Context is scoped to this paragraph. Never carry state between manual searches.
func prior(all []candidate, before int, kinds ...string) (candidate, bool) {
	var last candidate
	for _, c := range all {
		if c.end <= before && c.end > last.end && (len(kinds) == 0 || slices.Contains(kinds, c.kind)) {
			last = c
		}
	}
	return last, last.end > 0 && before-last.end <= 240
}
func (p *paragraph) expandContext(all *[]candidate) {
	add := func(c candidate) { *all = append(*all, c) }
	for _, c := range *all {
		key := "CONT_" + c.kind
		if c.kind == "named" {
			key = "RE_AND_SIM"
		} else if rules.rx[key] == nil || len(c.nums) < 2 {
			continue
		}
		for {
			m := p.at(key, c.end)
			if m.Match == nil || m.end() <= c.end {
				break
			}
			n := numeral(m.get("n", "n2"))
			if n == "" {
				break
			}
			start := m.Index
			for start < m.end() && (p.text[start] == ' ' || p.text[start] == ',') {
				start++
			}
			c = c.continuation(start, m.end())
			c.nums[len(c.nums)-1] = n
			add(c)
		}
	}
	for _, rule := range []string{"RE_DAF", "RE_SIMAN", "RE_BARE_SIM", "RE_SEIF", "RE_TUR_SHAM", "RE_COMM"} {
		p.each(rule, func(m match) {
			kind := "sa"
			if rule == "RE_DAF" {
				kind = "daf"
			} else if rule == "RE_TUR_SHAM" {
				kind = "tur"
			}
			prev, ok := prior(*all, m.Index, kind)
			if !ok {
				return
			}
			c := prev.continuation(m.Index, m.end())
			c.comment = ""
			switch rule {
			case "RE_DAF":
				c.nums = nil
				if !c.numbers(m.get("daf")) || c.nums[0] == "א" {
					return
				}
				c.side(m)
			case "RE_SIMAN", "RE_BARE_SIM":
				if rule == "RE_BARE_SIM" {
					if book, _ := rules.rx["RE_BOOKISH"].FindRunesMatch(p.text[max(0, m.Index-30):m.Index]); book != nil {
						return
					}
				}
				c.nums = nil
				if !c.numbers(m.get("sim")) {
					return
				}
				if s := m.get("s1", "s2"); s != "" && !c.numbers(s) {
					return
				}
			case "RE_SEIF":
				c.nums = c.nums[:1]
				if !c.numbers(m.get("s")) {
					return
				}
			case "RE_TUR_SHAM":
				c.use("TUR_TITLES", rules.Tables["TUR"][m.get("w")])
			case "RE_COMM":
				if m.get("sham") == "" || m.get("sim", "sim2") != "" {
					return
				}
				id := rules.Tables["COMMENTATORS"][m.get("c")]
				if part := rules.Tables["parts"][rules.Tables["FIXED_PART"][id]]; part != "" && part != c.part {
					return
				}
				c.kind = "com"
				c.title = ""
				c.use("COM_TITLES", id)
				c.nums = c.nums[:1]
				if !c.numbers(m.get("sk1", "sk2", "sk3", "sk4")) {
					return
				}
			}
			add(c)
		})
	}
	*all = nonOverlapping(*all)
	p.each("RE_RISH", func(m match) {
		who := m.get("r")
		id := rules.Tables["CTX_COMM"][who]
		fam := rules.Families[id]
		if len(fam) == 0 {
			fam = []string{"daf"}
		}
		for _, c := range *all {
			if m.begin("r") >= c.start && m.begin("r") < c.end {
				return
			}
			if c.start >= m.end() && c.start-m.end() < 12 && slices.Contains(fam, c.kind) {
				gap := strings.Trim(string(p.text[m.end():c.start]), " ,")
				if gap == "" || gap == "על" || gap == "ב" || gap == "ד" || gap == "ל" || gap == "על הפסוק" {
					c.start = m.begin("r")
					c.comment = id
					add(c)
					return
				}
			}
		}
		if slices.Contains(rules.Explicit, who) {
			return
		}
		if prev, ok := prior(*all, m.Index, fam...); ok {
			c := prev.continuation(m.begin("r"), m.end())
			c.comment = id
			add(c)
		}
	})
	*all = nonOverlapping(*all)
	p.each("RE_SHAM", func(m match) {
		g := m.GroupByName("x")
		if g.Length == 0 {
			g = m.GroupByName("y")
		}
		a, b := g.Index, g.Index+g.Length
		for a < b && p.text[a] == ' ' {
			a++
		}
		for a < b && p.text[b-1] == ' ' {
			b--
		}
		if prev, ok := prior(*all, a); ok {
			add(prev.continuation(a, b))
		}
	})
}
