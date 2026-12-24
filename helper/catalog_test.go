package main

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestCatalogAndSearch(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "seforim.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
    create table book(id integer primary key, title text, isBaseBook int);
    create table line(id integer primary key,bookId int,lineIndex int,heRef text,content text);
    create table tocText(id integer primary key,text text);
    create table tocEntry(bookId int,textId int,lineId int,level int);
    insert into book values(1,'ערובין',1),(2,'ספר בלי כותרות',1);
    insert into line values(1,1,0,null,'דף כ״ד ע״א'),(2,1,2,null,'דף כ״ד ע״ב'),(3,1,4,null,'דף כה.'),(4,2,42,null,'ניסוי');
    insert into tocText select id,content from line where bookId=1;
    insert into tocEntry select bookId,id,id,1 from line where bookId=1;
 `)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	var srv server
	configure := func(s string) error {
		data, _ := json.Marshal(map[string]string{"dbPath": s})
		_, e := srv.handle("config", data)
		return e
	}
	if err := configure(`"` + folder + `"`); err != nil {
		t.Fatal(err)
	}
	defer srv.lib.close()
	if err := configure(path + ".missing"); err == nil || srv.lib.path != path {
		t.Fatal("failed config replaced the working connection")
	}
	if _, err := srv.lib.db.Exec("update book set title='changed'"); err == nil {
		t.Fatal("database must be read-only")
	}
	for query, line := range map[string]int{"עירובין כד": 0, "ערובין כד:": 2, "עירובין כ״ד ע״ב": 2, "עירובין כ״ה.": 4} {
		matches := srv.lib.scan(query)
		if len(matches) != 1 || matches[0].Line != line {
			t.Errorf("%s got %v want line %d", query, matches, line)
		}
	}
	if hits := srv.lib.scan("עירובין כה:"); len(hits) != 0 {
		t.Errorf("missing amud B incorrectly resolved to %v", hits)
	}
	for _, c := range []struct {
		book                int64
		query               string
		offset, total, line int
	}{
		{0, "סֵפֶר", 0, 1, 0}, {1, "כד", 1, 2, 2}, {2, "", 0, 1, 42},
	} {
		p, err := srv.lib.page(c.book, c.query, c.offset)
		if err != nil || p.Total != c.total || len(p.Items) != 1 || p.Items[0].Line != c.line {
			t.Errorf("page %v: %v %v", c, p, err)
		}
	}
	for line, offset := range map[int]int{-1: 0, 0: 0, 3: 0, 99: 0} {
		p, err := srv.lib.pageAround(1, line)
		if err != nil || p.Offset != offset || p.Total != 3 {
			t.Errorf("around line %d: %v %v", line, p, err)
		}
	}
	if _, err := srv.lib.page(0, "", -1); err == nil {
		t.Fatal("negative offset accepted")
	}
}
