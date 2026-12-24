package main

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Fast gate for ordinary prose. A reference must contain a plausible numeral,
// a compact chapter or an explicit quotation mark. Go's regexp uses linear time.
var hasAddress = regexp.MustCompile(`(^|[^א-ת])[א-ת]{1,4}($|[^א-ת])|[0-9"']`)
var shortPart = regexp.MustCompile(`(?:^|[^א-ת])(?:[וב]?)(?:שוע\s+)?(יוד|אוח|חומ|אהע|אבהע|יו"ד|או"ח|אה"ע|חו"מ|יורה דעה|אורח חיים|אבן העזר|חושן משפט)\s+(?:סימן\s+)?([א-ת"']{1,6}|[0-9]{1,3})(?:\s+(?:סעיף\s+|ס")([א-ת"']{1,6}|[0-9]{1,3}))?(?:$|[^א-ת])`)

func (p *paragraph) shortParts(s string, add func(candidate)) {
	for _, loc := range shortPart.FindAllStringSubmatchIndex(s, -1) {
		word := s[loc[2]:loc[3]]
		part := partName(word)
		if part == "" {
			for k, v := range saParts {
				if slices.Contains(v, word) {
					part = k
					break
				}
			}
		}
		if part == "" {
			continue
		}
		c := candidate{kind: "sa", part: part, title: "שולחן ערוך, " + part, start: len([]rune(s[:loc[2]]))}
		if !c.numbers(s[loc[4]:loc[5]]) {
			continue
		}
		end := loc[5]
		if loc[6] >= 0 {
			if !c.numbers(s[loc[6]:loc[7]]) {
				continue
			}
			end = loc[7]
		}
		c.end = len([]rune(s[:end]))
		add(c)
	}
}

// Detection has no dependency on SQLite. A candidate alone never grants a citation.
func (p *paragraph) recognize() []candidate {
	s := string(p.text)
	p.normalized = s
	if !hasAddress.MatchString(s) {
		return nil
	}
	var all []candidate
	add := func(c candidate) {
		if c.start >= c.end || len(c.nums) == 0 {
			return
		}
		all = append(all, c)
	}
	p.shortParts(s, add)
	if !strings.ContainsAny(s, "\"'0123456789") && !plausibleWords(s) {
		return all
	}
	for _, rule := range []string{
		"UNIT_kitzur", "UNIT_adam", "UNIT_chinuch", "UNIT_igrot", "RE_RESP", "RE_RESP_ANY", "RE_TH",
		"RE_SHORT_HALACHA", "RE_COMM", "RE_COMM2", "RE_SIM_COMM", "RE_SIM_BOOK", "RE_COMM_SIM",
		"BOOK", "RE_MSHC", "RE_YERC", "RE_YER", "RE_MSH", "RE_TNK", "RE_TUR", "RE_RMB1", "RE_RMB2", "RE_RMB3", "RE_GEM", "RE_SA",
	} {
		p.each(rule, func(m match) {
			c, ok := p.explicit(rule, m)
			if ok {
				add(c)
			}
		})
	}
	// Keep the most specific interpretation when a book contains another book's name.
	all = nonOverlapping(all)
	if len(all) > 0 {
		p.expandContext(&all)
	}
	return nonOverlapping(all)
}
func plausibleWords(s string) bool {
	for _, word := range strings.Fields(s) {
		if numeral(strings.Trim(word, "()[]{}.;:,!?")) != "" {
			return true
		}
	}
	return false
}
func nonOverlapping(all []candidate) []candidate {
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].start == all[j].start {
			return all[i].end > all[j].end
		}
		return all[i].start < all[j].start
	})
	out := all[:0]
	for _, c := range all {
		if len(out) == 0 || out[len(out)-1].end <= c.start {
			out = append(out, c)
		}
	}
	return out
}

func (p *paragraph) explicit(rule string, m match) (candidate, bool) {
	c := candidate{start: m.Index, end: m.end(), part: partName(m.get("part"))}
	get := m.get
	dict := rules.Tables
	invalid := candidate{}
	var required, optional string
	switch rule {
	case "RE_TNK":
		c.kind = "tnk"
		c.title = dict["TANAKH"][get("b")]
		required, optional = get("c"), get("v")
		if get("pw", "vw", "sep") == "" && !strings.ContainsAny(required+optional, "'\"") {
			tail := strings.TrimSpace(string(p.text[c.end:min(c.end+12, len(p.text))]))
			if (tail != "" && !strings.ContainsRune(")].,;", []rune(tail)[0])) || len([]rune(required)) > 2 || len([]rune(optional)) > 2 {
				return invalid, false
			}
		}
	case "RE_GEM":
		c.kind = "daf"
		c.title = get("t")
		c.tractate = c.title
		if !c.numbers(get("daf")) || c.nums[0] == "א" || len([]rune(c.nums[0])) > 3 {
			return invalid, false
		}
		c.side(m)
		if len(c.nums) == 1 && get("dw", "g") == "" && get("daf") == c.nums[0] && len([]rune(c.nums[0])) > 2 {
			return invalid, false
		}
		if get("rif") != "" {
			c.title = ""
			c.use("RISHON_TITLES", "rif")
		}
		return c, true
	case "RE_RMB1", "RE_RMB2", "RE_RMB3":
		if rule == "RE_RMB3" && get("rm") == "" {
			return invalid, false
		}
		c.kind = "rmb"
		name := dict["_RMB_NAMES"][get("n")]
		c.title = "משנה תורה, הלכות " + name
		c.specs = []string{"משנה תורה " + name, "הלכות " + name, "רמב״ם הלכות " + name}
		required, optional = get("p", "p2"), get("h", "h2")
	case "RE_MSH", "RE_MSHC", "RE_YER", "RE_YERC":
		tr := get("t")
		if tr == "" {
			return invalid, false
		}
		c.tractate = tr
		if strings.HasPrefix(rule, "RE_YER") {
			c.kind = "yer"
			c.title = "תלמוד ירושלמי " + tr
			c.specs = []string{"ירושלמי " + tr}
		} else {
			c.kind = "msh"
			c.title = "משנה " + tr
		}
		required, optional = get("p", "p2", "c"), get("h", "h2", "m", "m2", "v")
		if r := get("r"); r != "" {
			c.start = m.begin("r")
			c.comment = dict["CTX_COMM"][r]
			if c.comment == "" {
				return invalid, false
			}
		}
	case "RE_SA", "RE_SHORT_HALACHA":
		c.kind = "sa"
		c.start = m.begin("core")
		c.title = "שולחן ערוך, " + c.part
		if get("mb") != "" {
			c.title = "משנה ברורה"
			c.kind = "com"
		} else if c.part == "" {
			return invalid, false
		}
		required, optional = get("sim"), get("s1", "s2", "s3", "unit")
		if strings.HasPrefix(optional, `ס"`) {
			optional = strings.TrimPrefix(optional, `ס"`)
		}
	case "RE_TUR":
		c.kind = "tur"
		c.use("TUR_TITLES", dict["TUR"][get("w")])
		required = get("sim", "simq")
	case "RE_COMM", "RE_COMM_SIM", "RE_SIM_COMM", "RE_COMM2", "RE_SIM_BOOK":
		c.kind = "com"
		who := get("c")
		id := dict["COMMENTATORS"][who]
		if who == "" && rule == "RE_SIM_COMM" {
			text := p.text[max(0, m.Index-40):m.Index]
			if prev, _ := rules.rx["_RE_COMM_BEFORE"].FindRunesMatch(text); prev != nil {
				return invalid, false
			}
			near := paragraph{text: text}
			near.each("_RE_COMM_ANY", func(hit match) { who = hit.GroupByNumber(1).String() })
			id = dict["COMMENTATORS"][who]
			c.contextual = true
		}
		if who == "" {
			return invalid, false
		}
		if rule != "RE_SIM_COMM" {
			c.start = m.begin("c")
		}
		if fixed := dict["parts"][dict["FIXED_PART"][id]]; fixed != "" {
			if c.part != "" && c.part != fixed {
				return invalid, false
			}
			c.part = fixed
		}
		c.use("COM_TITLES", id)
		if rule == "RE_SIM_BOOK" {
			c.use("SIM_BOOK_TITLES", dict["SIM_BOOKS"][who])
		}
		if rule == "RE_COMM2" {
			c.use("SEARCH_TITLES", dict["SECTIONED"][who])
		}
		if len(c.specs) == 0 {
			c.title = who
		}
		required, optional = get("sim", "sim2", "sim0"), get("sk1", "sk2", "sk3", "sk4", "aa", "ab", "ba", "bb", "b3", "ka", "kb", "k")
	case "RE_RESP", "RE_RESP_ANY":
		c.kind = "named"
		c.use("named", dict["RESP_ALL"][get("np", "na")])
		if rule == "RE_RESP_ANY" {
			c.title = "שו״ת " + get("nm")
		}
		c.part = partName(get("m1part", "m2part"))
		if ch := get("m1c1", "m1c2", "m2c1", "m2c2"); ch != "" && !c.numbers(ch) {
			return invalid, false
		}
		required = get("sim", "simq")
	case "RE_TH":
		c.kind = "named"
		c.use("named", dict["TH_BOOKS"][get("n")])
		required, optional = get("b", "b2"), get("s", "s2")
	case "BOOK":
		return p.structuredBook(m)
	default:
		c.kind = "unit"
		c.title = dict["structured"][strings.TrimPrefix(rule, "UNIT_")]
		if vol := get("volume"); vol != "" && !c.numbers(vol) {
			return invalid, false
		}
		required = get("num")
	}
	if !c.numbers(required) || optional != "" && !c.numbers(optional) {
		return invalid, false
	}
	return c, true
}

// Books with several levels of headings. Consume only a contiguous address.
func (p *paragraph) structuredBook(m match) (candidate, bool) {
	name := m.get("n")
	id := rules.Tables["books"][name]
	c := candidate{kind: "book", start: m.begin("n"), end: m.end()}
	c.use("books", id)
	fields := map[string]string{}
	main, keyword := false, false
	for {
		sep := p.at("SEP", c.end)
		if sep.Match == nil {
			break
		}
		at := sep.end()
		prev := c.end
		for _, k := range rules.Fields {
			if fields[k] != "" {
				continue
			}
			token := p.at("FIELD_"+k, at)
			if token.Match == nil {
				continue
			}
			v := token.get("v", "v2", "v3", "v4")
			switch k {
			case "part":
				c.part = partName(v)
			case "tr":
				c.tractate = v
			case "topic", "hil":
				c.title = name + " " + v
			default:
				v = numeral(v)
			}
			if v == "" {
				continue
			}
			fields[k] = v
			c.end = token.end()
			main = main || slices.Contains(rules.Main, k)
			keyword = keyword || slices.Contains([]string{"sim", "mitzvah", "klal", "aseh", "lav", "parasha"}, k)
			if k == "daf" {
				fields["side"] = token.get("a")
			}
			break
		}
		if prev == c.end {
			if !main && len(fields) > 0 {
				q := p.at("QUOTED", at)
				if q.Match != nil && numeral(q.get("v")) != "" {
					main = true
					fields["sim"] = numeral(q.get("v"))
					c.end = q.end()
				}
			}
			break
		}
	}
	if !main || slices.Contains(rules.NeedsTractate, id) && c.tractate == "" || slices.Contains(rules.NeedsKeyword, name) && !keyword {
		return c, false
	}
	for _, k := range rules.Order {
		if v := fields[k]; v != "" && k != "part" && k != "tr" && k != "topic" && k != "hil" {
			c.nums = append(c.nums, v)
			if k == "daf" && fields["side"] != "" {
				c.nums = append(c.nums, fields["side"])
			}
		}
	}
	return c, true
}
