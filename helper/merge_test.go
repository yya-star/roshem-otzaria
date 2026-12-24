package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMergedReader(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "אוצריא שלי")
	folder := filepath.Join(sub, "books")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, "seforim.db")
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
 create table book(id integer primary key,title text,isBaseBook integer);
 create table line(id integer primary key,bookId int,lineIndex int,heRef text,content text);
 create table connection_type(id integer,name text);
 create table link(sourceLineId int,targetLineId int,connectionTypeId int);
 create table default_commentator(bookId int,commentatorBookId int,position int);
 insert into book values (1,'ספר הדגמה',1),(2,'א הדגמה',0),(3,'ב הדגמה',0),(4,'הדגמה',1);
 insert into line values(1,1,0,'בדיקה א','1'),(2,2,7,'בדיקה ב','2'),(3,3,9,'בדיקה ג','3');
 insert into connection_type values(1,'COMMENTARY');
 insert into link values(1,2,1),(3,1,1),(1,3,1);
 insert into default_commentator values(1,3,1);`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPDATA", root)
	if err = os.Mkdir(filepath.Join(root, "otzaria"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "otzaria", "library_database_path.txt"), []byte("\ufeff\""+sub+"\""), 0600); err != nil {
		t.Fatal(err)
	}
	path, _ := findDB("")
	if path != file {
		t.Fatalf("automatic discovery failed %s", path)
	}
	l, err := openLibrary(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	page, err := l.page(0, "הדגמה", 0)
	if err != nil || page.Total != 4 || page.Items[0].Book != 4 || page.Items[1].Book != 1 {
		t.Fatal(page, err)
	}
	toc, err := l.page(1, "", 0)
	if err != nil || toc.Total != 1 || toc.Items[0].Line != 0 {
		t.Fatal(toc, err)
	}
	comments, err := l.comments(json.RawMessage(`{"book":1,"focus":0}`))
	if err != nil || len(comments.Items) != 2 || comments.Items[0].Book != 3 {
		t.Fatal(comments, err)
	}
}

func TestSectionBoundary(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("create table line(bookId int,lineIndex int); insert into line values(1,20)"); err != nil {
		t.Fatal(err)
	}
	l := &library{db: db, tocs: map[int64][]tocEntry{1: {{line: 0, level: 1}, {line: 1, level: 2}, {line: 10, level: 1}, {line: 11, level: 2}}}}
	_, _, _, _, n := l.section(1, 1)
	_, _, _, p, _ := l.section(1, 10)
	if n == nil || *n != 10 || p == nil || *p != 0 {
		t.Fatal("lost navigation at boundary")
	}
}
