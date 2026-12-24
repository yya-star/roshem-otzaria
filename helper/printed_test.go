package main

import (
	"database/sql"
	"strings"
	"testing"
)

func TestPrintedWithoutIndex(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
 create table line(bookId int,lineIndex int,heRef text);
 insert into line values(1,0,'פנקס ניסוי, פרק י״ב סעיף ג'),(1,1,'פנקס ניסוי פרק יב סעיף ד'),
 (1,2,'פנקס ניסוי, פרק י״ב, סעיף ד'),(1,3,'פנקס ניסוי פרק יב סעיף ה–ו'),
 (1,4,'פנקס ניסוי, דף כג:'),(1,5,'פנקס ניסוי, דף כג.'),
 (1,6,'פנקס ניסוי, פרק ד'),(2,7,'פנקס ניסוי ד, פרק ח'),(3,0,'כותר כפול א'),
 (1,8,'פרק ט, סעיף ב');`)
	if err != nil {
		t.Fatal(err)
	}
	l := &library{db: db, catalog: []catalogItem{
		{Book: 1, Title: "פנקס ניסוי"}, {Book: 2, Title: "פנקס ניסוי ד"},
		{Book: 3, Title: "כותר כפול"}, {Book: 4, Title: "כותר כפול"},
	}}
	for q, want := range map[string]int{"פנקס ניסוי יב ג": 0, "פנקס ניסוי, 12:3": 0, "פנקס ניסוי כג:": 4, "פנקס ניסוי כ״ג:": 4, "פנקס ניסוי כג.": 5, "פנקס ניסוי ד ח": 7, "פנקס ניסוי ט ב": 8} {
		hit, err := l.printed(q)
		if err != nil || hit.Book == 0 || hit.Line != want || hit.Ref == "" {
			t.Errorf("%s: %+v %v", q, hit, err)
		}
	}
	for _, q := range []string{"כותר כפול א", "פנקס ניסוי 12 4"} {
		hit, err := l.printed(q)
		if err != nil || !hit.Ambiguous || hit.Book != 0 {
			t.Errorf("%s: %+v %v", q, hit, err)
		}
	}
	for _, q := range []string{"פנקס ניסוי", "פנקס ניסוי ד", "פנקס ניסוי יב ה", "פנקס ניסוי יב ג-ד", "פנקס ניסוי יב ג (ט)", "פנקס יב ג", "פנקס ניסוי יב ג; ד", "פנקס ניסוי כג", strings.Repeat("א", 150)} {
		hit, err := l.printed(q)
		if err != nil || hit != (printedResult{}) {
			t.Errorf("%s: %+v %v", q, hit, err)
		}
	}
}
