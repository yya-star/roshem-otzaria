package main

import "testing"

func TestMandatoryLiterals(t *testing.T) {
	for _, p := range []string{`(?:(?<a>אב|גד)(?!ט))?`, `(?<a>אב|גד)(?!ט)|זר`, `(?<a>אב|גד)?`, `(?<a>אב|ג.)(?!ט)`} {
		if len(requiredLiterals(p, "a")) != 0 {
			t.Fatal(p)
		}
	}
	total := 0
	for rule := range requiredGroup {
		words := rules.literals[rule]
		if len(words) == 0 {
			t.Log("full matcher only", rule)
		}
		for _, word := range words {
			total++
			if !rules.possible(rule, "ול"+word+" ב") {
				t.Fatal(rule, word)
			}
		}
	}
	if total < 500 {
		t.Fatal(total)
	}
	t.Log("literal alternatives", total)
}
