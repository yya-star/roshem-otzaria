package main

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"
)

func TestOfflineDetection(t *testing.T) {
	cases := []struct {
		text  string
		count int
	}{
		{"שבת כה", 1}, {"עירובין כד", 1}, {"פסחים כד", 1}, {"יוד כג", 1}, {"יו״ד כג", 1},
		{"בראשית א, ב. עיין שם", 2}, {"בראשית א, ב. עי״ש", 2}, {"בראשית א, ב. עיי״ש", 2},
		{"שבת כג. וכן בדף כד. עי״ש", 3}, {"בראשית א, ב (שם)", 2}, {"בראשית א, ב [שם]", 2},
		{"שו״ע יו״ד סימן כג סעיף ג וסעיף ד", 2}, {"רמב״ם הלכות שבת פרק ג הלכה ב והלכה ד", 2},
		{"ירושלמי ברכות פרק א הלכה ב", 1}, {"בראשית 1:2", 1}, {"שו״ע או״ח א ס״א", 1},
		{"רמב״ם הל׳ שבת פ״א ה״ב", 1}, {"📚 בְּרֵאשִׁית א, ב", 1}, {"שבת שלום ומבורך", 0},
		{"עיין שם", 0}, {"ראיתי יוד אחת", 0}, {"(שם)", 0}, {"וכן בדף כד.", 0}, {"אין הפניה בפסקה הזאת", 0},
	}
	var offline *library
	for _, c := range cases {
		hits := offline.inspect(c.text)
		if len(hits) != c.count {
			t.Errorf("%q: got %+v", c.text, hits)
		}
		raw := utf16.Encode([]rune(c.text))
		end := 0
		for _, h := range hits {
			if !h.Pending || h.Book != 0 || h.Start < end || h.End <= h.Start || h.End > len(raw) ||
				string(utf16.Decode(raw[h.Start:h.End])) != h.Label {
				t.Errorf("%q: %+v", c.text, h)
			}
			end = h.End
		}
	}
}

func testLibrary(t *testing.T) *library {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seforim.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
 create table book(id integer primary key,title text,isBaseBook int);
 create table line(id integer primary key,bookId int,lineIndex int,heRef text,content text);
 create table tocText(id integer primary key,text text);
 create table tocEntry(bookId int,textId int,lineId int,level int);
 create table connection_type(id int,name text);
 create table link(sourceLineId int,targetLineId int,connectionTypeId int);
 insert into connection_type values(1,'COMMENTARY');
 insert into book values(1,'שבת',1),(2,'פירוש ראשון',0),(3,'פירוש שני',0),
 (4,'שולחן ערוך, יורה דעה',1),(5,'משנה תורה, הלכות שבת',1),(6,'תלמוד ירושלמי ברכות',1);
 insert into line values(100,1,0,null,'דף כג.'),(101,1,1,'שבת כג.','א'),
 (110,1,10,null,'דף כד.'),(111,1,11,'שבת כד.','ב'),
 (201,2,1,'פירוש ראשון א','א'),(301,3,1,'פירוש שני א','ב'),
 (401,4,1,'שולחן ערוך, יורה דעה כג, ג','ג'),(402,4,2,'שולחן ערוך, יורה דעה כג, ד','ד'),
 (501,5,1,'משנה תורה, הלכות שבת ג, ב','ב'),(502,5,2,'משנה תורה, הלכות שבת ג, ד','ד'),
 (601,6,1,'תלמוד ירושלמי ברכות א, ב','ב');
 insert into tocText select id,content from line where heRef is null;
 insert into tocEntry select bookId,id,id,1 from line where heRef is null;
 insert into link values(101,201,1),(201,101,1),(301,101,1);
 `)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	lib, err := openLibrary(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lib.close)
	return lib
}

func TestContextAndUniqueLinks(t *testing.T) {
	l := testLibrary(t)
	for _, c := range []struct {
		text  string
		book  int64
		lines []int
	}{
		{"שבת כג. וכן בדף כד. עיין שם", 1, []int{0, 10, 10}},
		{"שו״ע יו״ד סימן כג סעיף ג וסעיף ד", 4, []int{1, 2}},
		{"רמב״ם הלכות שבת פרק ג הלכה ב והלכה ד", 5, []int{1, 2}},
		{"ירושלמי ברכות פרק א הלכה ב", 6, []int{1}},
	} {
		got := l.inspect(c.text)
		if len(got) != len(c.lines) {
			t.Errorf("%s: %v", c.text, got)
			continue
		}
		for i, h := range got {
			if h.Pending || h.Book != c.book || h.Line != c.lines[i] {
				t.Errorf("%s: %v", c.text, got)
			}
		}
	}
	hits := l.inspect("שבת כג. שבת כד: עיין שם")
	if len(hits) != 3 || hits[0].Pending || !hits[1].Pending || !hits[2].Pending {
		t.Fatal(hits)
	}
	if len(l.inspect("עיין שם")) != 0 {
		t.Fatal("state leaked between requests")
	}
	page, err := l.comments(json.RawMessage(`{"book":1,"focus":1}`))
	if err != nil || len(page.Items) != 2 || page.Items[0].Book != 2 || page.Items[1].Book != 3 {
		t.Fatal(page, err)
	}
	if _, err := l.restore(json.RawMessage(`{"title":"פירוש ראשון","ref":"פירוש ראשון א"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := l.restore(json.RawMessage(`{"title":"פירוש שני","ref":"פירוש ראשון א"}`)); err == nil {
		t.Fatal("wrong book restored")
	}
}

func TestIndependentScans(t *testing.T) {
	lib := testLibrary(t)
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 4 {
				if (i+j)%2 == 0 {
					if got := lib.inspect("שבת כג. עיין שם"); len(got) != 2 || got[1].Book != 1 {
						t.Error(got)
					}
				} else if len(lib.inspect("עיין שם")) != 0 {
					t.Error("state was shared")
				}
			}
		}()
	}
	wg.Wait()
}

func BenchmarkText(b *testing.B) {
	var l *library
	s := strings.Repeat("מילים רגילות בתוך חיבור ארוך שאין בו שום הפניה. ", 6)
	for b.Loop() {
		l.inspect(s)
	}
}
