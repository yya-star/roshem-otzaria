package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

type batch struct {
	Paras   []struct{ Key, Text string }
	Offline bool
}
type scanResult struct {
	Key  string  `json:"key"`
	Refs []found `json:"refs"`
}

func (s *server) scanRequest(raw json.RawMessage, advanced bool) (any, error) {
	var q batch
	if err := json.Unmarshal(raw, &q); err != nil {
		return nil, err
	}
	var lib *library
	if !q.Offline {
		var err error
		lib, err = s.library()
		if err != nil {
			return nil, err
		}
	}
	out := []scanResult{}
	for _, p := range q.Paras {
		var hits []found
		if advanced || lib == nil {
			hits = lib.inspect(p.Text)
		} else {
			hits = lib.scan(p.Text)
		}
		if len(hits) > 0 {
			out = append(out, scanResult{p.Key, hits})
		}
	}
	return out, nil
}
func (l *library) diagnostics(manual bool) map[string]any {
	present := func(q string) bool {
		r, e := l.db.Query(q)
		if e != nil {
			return false
		}
		r.Close()
		return true
	}
	return map[string]any{"db": l.path, "books": len(l.books), "manual": manual,
		"indexed":    present("select refKeyHash from line_ref limit 0"),
		"contents":   l.hasContents,
		"links":      present("select sourceLineId,targetLineId,connectionTypeId from link limit 0") && present("select id,name from connection_type limit 0"),
		"compressed": l.contentTable == "line_content"}
}
func friendly(e error) string {
	msg := e.Error()
	switch {
	case strings.Contains(msg, "SQLITE_BUSY"), strings.Contains(msg, "locked"):
		return "ספריית אוצריא בשימוש. המתינו לסיום העדכון ונסו שוב."
	case strings.Contains(msg, "malformed"), strings.Contains(msg, "not a database"):
		return "הקובץ פגום או שאינו מאגר ספרים תקין."
	case strings.Contains(msg, "no such"):
		return "חלק מטבלאות הספרייה חסרות. בדקו את גרסת המאגר."
	case strings.Contains(msg, "unable to open"):
		return "אין גישה למאגר. בדקו את מיקום הקובץ ואת הרשאות הקריאה."
	case errors.Is(e, sql.ErrNoRows):
		return "השורה המבוקשת חסרה במאגר."
	}
	return msg
}

func (l *library) restore(raw json.RawMessage) (any, error) {
	var q struct{ Title, Ref string }
	if json.Unmarshal(raw, &q) != nil || q.Title == "" || q.Ref == "" {
		return nil, errNotFound
	}
	rows, err := l.db.Query(`select l.bookId,l.lineIndex from line l join book b on b.id=l.bookId
 where b.title=? and l.heRef=? limit 2`, q.Title, q.Ref)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var id int64
	var n int
	if !rows.Next() || rows.Scan(&id, &n) != nil || rows.Next() || rows.Err() != nil {
		return nil, errors.New("אין התאמה יחידה למקור השמור. חפשו שוב לפי מראה המקום.")
	}
	return map[string]any{"book": id, "line": n}, nil
}
