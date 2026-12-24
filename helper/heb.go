package main

import "strings"

var gemVal = map[rune]int{'א': 1, 'ב': 2, 'ג': 3, 'ד': 4, 'ה': 5, 'ו': 6, 'ז': 7, 'ח': 8, 'ט': 9, 'י': 10, 'כ': 20, 'ל': 30,
	'מ': 40, 'נ': 50, 'ס': 60, 'ע': 70, 'פ': 80, 'צ': 90, 'ק': 100, 'ר': 200, 'ש': 300, 'ת': 400}

// gem: מספר עברי ("ק"ה" → 105), או 0 אם אינו מספר תקין – כדי לא לתפוס מילים רגילות
func gem(s string) int {
	s = strings.Map(func(r rune) rune {
		if isQuote(r) {
			return -1
		}
		return r
	}, s)
	rs := []rune(s)
	max := 4
	if strings.HasPrefix(s, "תת") {
		max = 6
	}
	if len(rs) == 0 || len(rs) > max {
		return 0
	}
	vals := make([]int, len(rs))
	for i, r := range rs {
		v, ok := gemVal[r]
		if !ok {
			return 0
		}
		vals[i] = v
	}
	head := vals
	if strings.HasSuffix(s, "טו") || strings.HasSuffix(s, "טז") {
		head = vals[:len(vals)-2]
	}
	for i := 1; i < len(head); i++ {
		if head[i-1] < head[i] {
			return 0
		}
	}
	if len(head) > 0 && len(vals) > len(head) && head[len(head)-1] < 10 {
		return 0
	}
	sum := 0
	for _, v := range vals {
		sum += v
	}
	return sum
}

// heb: מספר → אותיות בלי גרשיים (כמו במפתחות של אוצריא: 242 → רמב, 15 → טו)
func heb(n int) string {
	if n <= 0 {
		return ""
	}
	var b strings.Builder
	for n >= 400 {
		b.WriteRune('ת')
		n -= 400
	}
	for _, h := range []struct {
		v int
		r rune
	}{{300, 'ש'}, {200, 'ר'}, {100, 'ק'}} {
		if n >= h.v {
			b.WriteRune(h.r)
			n -= h.v
		}
	}
	switch n % 100 {
	case 15:
		b.WriteString("טו")
		return b.String()
	case 16:
		b.WriteString("טז")
		return b.String()
	}
	if t := n / 10; t > 0 {
		b.WriteRune([]rune("יכלמנסעפצ")[t-1])
	}
	if o := n % 10; o > 0 {
		b.WriteRune([]rune("אבגדהוזחט")[o-1])
	}
	return b.String()
}
