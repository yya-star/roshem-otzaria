// Translated to Go, with changes (2026), from RefKey.kt in SeforimLibrary:
// https://github.com/Otzaria/SeforimLibrary
// Copyright (C) 2025 Elie Gambache and the SeforimLibrary contributors.
// Licensed under the GNU AGPL v3 with additional terms under section 7; see LICENSE.
// Powered by the technologies that drive Zayit — https://zayitapp.com/

package main

// מפתח ההפניה של אוצריא (RefKey ב־SeforimLibrary): ההפניה בלי שם הספר, אחרי נרמול.
// בטבלה line_ref שמור ה־hash שלו לכל שורה, ולכן הנרמול חייב להיות זהה בדיוק.
// ביטויי ה־lookbehind של המקור כתובים כאן כבדיקות ידניות (ל־regexp של Go אין lookbehind).

import (
	"regexp"
	"strings"
)

var locatorWords = map[string]bool{"פרק": true, "פסוק": true, "פסקה": true, "סעיף": true, "סימן": true, "הלכה": true,
	"משנה": true, "מאמר": true, "דף": true, "עמוד": true, "אות": true}

const keyNum = `(?:[0-9]+|[א-ת]{1,3}(?:["'״׳][א-ת]{1,2})?)`

var trailingRange = regexp.MustCompile(`(?:^|[ \t\n\x0b\f\r,.:])` + keyNum + `[.:]?[ \t\n\x0b\f\r]*([-–־])[ \t\n\x0b\f\r]*` + keyNum + `[.:]?[ \t\n\x0b\f\r]*$`)

func isHeb(r rune) bool   { return r >= 'א' && r <= 'ת' }
func isQuote(r rune) bool { return r == '"' || r == '\'' || r == '״' || r == '׳' }
func isJavaSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\x0b' || r == '\f' || r == '\r'
}
func isPoint(r rune) bool    { return r >= 0x0591 && r <= 0x05C7 }
func isHebBlock(r rune) bool { return r >= 0x0590 && r <= 0x05FF }
func isAsciiAlnum(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

// expandDaf: "ב." → "ב א", "ב:" → "ב ב" (רק מספר של 1–3 אותיות שלפניו אין אות או גרש)
func expandDaf(s []rune) []rune {
	out := make([]rune, 0, len(s)+4)
	for i := 0; i < len(s); i++ {
		r := s[i]
		if (r == '.' || r == ':') && i > 0 && isHeb(s[i-1]) {
			j := i
			for j > 0 && isHeb(s[j-1]) {
				j--
			}
			n := i - j
			follow := i+1 == len(s) || s[i+1] == ',' || isJavaSpace(s[i+1])
			if n >= 1 && n <= 3 && (j == 0 || !(isHeb(s[j-1]) || isQuote(s[j-1]))) && follow {
				if r == '.' {
					out = append(out, ' ', 'א')
				} else {
					out = append(out, ' ', 'ב')
				}
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

// amud: ע"א → א, ע"ב → ב (כמילה בפני עצמה)
func amud(s []rune) []rune {
	out := make([]rune, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == 'ע' && i+2 < len(s) && isQuote(s[i+1]) && (s[i+2] == 'א' || s[i+2] == 'ב') &&
			(i == 0 || !isHeb(s[i-1])) && (i+3 == len(s) || !isHeb(s[i+3])) {
			out = append(out, s[i+2])
			i += 2
			continue
		}
		out = append(out, s[i])
	}
	return out
}

func refTokens(ref string) []string {
	head := ref
	if m := trailingRange.FindStringSubmatchIndex(ref); m != nil && m[2] > 0 {
		head = ref[:m[2]]
	}
	s := expandDaf([]rune(head))
	for i, r := range s {
		if r == '־' || r == '׀' || r == '|' {
			s[i] = ' '
		}
	}
	clean := s[:0:0]
	for _, r := range s {
		if !isPoint(r) {
			clean = append(clean, r)
		}
	}
	s = amud(clean)
	var b strings.Builder
	for _, r := range s {
		switch {
		case isQuote(r):
		case isAsciiAlnum(r) || isHebBlock(r) || isJavaSpace(r):
			if r >= 'A' && r <= 'Z' {
				r += 'a' - 'A'
			}
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	var out []string
	for _, t := range strings.FieldsFunc(b.String(), isJavaSpace) {
		if !locatorWords[t] {
			out = append(out, t)
		}
	}
	return out
}

// refKeyOf: המפתח הקנוני של הפניה ("" – אין)
func refKeyOf(ref string) string { return strings.Join(refTokens(ref), " ") }

// hashKey: FNV-1a 64 על בתי UTF-8, כמספר עם סימן (Long ב־Kotlin)
func hashKey(key string) int64 {
	h := uint64(0xcbf29ce484222325)
	for i := 0; i < len(key); i++ {
		h ^= uint64(key[i])
		h *= 0x100000001b3
	}
	return int64(h)
}
