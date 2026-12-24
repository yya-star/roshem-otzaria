package main

// גישה למאגר של אוצריא (seforim.db) – לקריאה בלבד. הטקסט של כל שורה שמור כמסגרת zstd עם מילון (zstd_dict).

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/klauspost/compress/zstd"
	_ "modernc.org/sqlite"
)

var zstdMagic = []byte{0x28, 0xb5, 0x2f, 0xfd}

type library struct {
	catalog       []catalogItem
	ranked        []catalogItem
	hasContents   bool
	hasPreference bool
	patternBooks  map[string][]int64
	contentTable  string
	hasOrder      bool
	path          string
	db            *sql.DB
	dec           *zstd.Decoder
	mu            sync.Mutex
	names         *nameIndex
	books         map[int64]bookInfo
	tocs          map[int64][]tocEntry
}

type bookInfo struct {
	ID     int64
	Title  string
	Base   bool
	Order  int
	Parent string // שם הספר שעליו הוא מפרש (מקטגוריה או מהכותרת "… על …"), לתצוגה
}

func otzariaAppData() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "AppData", "Roaming")
	}
	return filepath.Join(base, "otzaria")
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// findDB: הנתיב למאגר – מההגדרה, מהגדרות אוצריא, או מהמקומות הרגילים. tried – מה נבדק (להודעה)
func findDB(override string) (string, []string) {
	var tried []string
	try := func(p string) string {
		p = strings.Trim(strings.TrimSpace(p), `"`)
		if p == "" {
			return ""
		}
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			direct := filepath.Join(p, "seforim.db")
			if isFile(direct) {
				return direct
			}
			tried = append(tried, direct)
			p = filepath.Join(p, "books", "seforim.db")
		}
		if isFile(p) {
			return p
		}
		tried = append(tried, p)
		return ""
	}
	override = strings.Trim(strings.TrimSpace(override), `"`)
	if override != "" {
		if p := try(override); p != "" {
			return p, nil
		}
		return "", tried
	}
	root := otzariaAppData()
	readJSON := func(name string, v any) bool {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return false
		}
		b = []byte(strings.TrimPrefix(string(b), "\ufeff"))
		return json.Unmarshal(b, v) == nil
	}
	var caps struct{ LibraryDbPath string }
	if readJSON("otzaria_capabilities.json", &caps) {
		if p := try(caps.LibraryDbPath); p != "" {
			return p, nil
		}
	}
	if b, err := os.ReadFile(filepath.Join(root, "library_database_path.txt")); err == nil {
		if p := try(strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff"))); p != "" {
			return p, nil
		}
	}
	var prefs map[string]any
	if readJSON("shared_preferences.json", &prefs) {
		if lib, _ := prefs["flutter.key-library-path"].(string); lib != "" {
			if p := try(filepath.Join(lib, "seforim.db")); p != "" {
				return p, nil
			}
			if p := try(filepath.Join(lib, "books", "seforim.db")); p != "" {
				return p, nil
			}
		}
	}
	for _, p := range []string{filepath.Join(root, "books", "seforim.db"), `C:\ProgramData\otzaria\books\seforim.db`} {
		if p := try(p); p != "" {
			return p, nil
		}
	}
	return "", tried
}

func openLibrary(path string) (*library, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	path = absolute
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if filepath.VolumeName(path) != "" {
		u.Path = "/" + u.Path
	}
	db, err := sql.Open("sqlite", u.String()+"?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	has := func(q string) bool {
		rows, err := db.Query(q)
		if err != nil {
			return false
		}
		rows.Close()
		return true
	}
	contentTable := "line_content"
	if !has("select id,content from line_content limit 0") {
		if !has("select id,content from line limit 0") {
			db.Close()
			return nil, errors.New("לא נמצאה טבלת טקסט תקינה במאגר אוצריא")
		}
		contentTable = "line"
	}
	hasOrder := has("select orderIndex from book limit 0")
	var dict []byte
	if has("select dict from zstd_dict limit 0") {
		if err := db.QueryRow("select dict from zstd_dict limit 1").Scan(&dict); err != nil && !errors.Is(err, sql.ErrNoRows) {
			db.Close()
			return nil, err
		}
	}
	opts := []zstd.DOption{zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64 << 20)}
	if len(dict) > 0 {
		opts = append(opts, zstd.WithDecoderDicts(dict))
	}
	dec, err := zstd.NewReader(nil, opts...)
	if err != nil {
		db.Close()
		return nil, err
	}
	hasContents := has("select bookId,textId,lineId,level from tocEntry limit 0") && has("select id,text from tocText limit 0")
	hasPreference := has("select bookId,commentatorBookId,position from default_commentator limit 0")
	lib := &library{hasContents: hasContents, hasPreference: hasPreference, hasOrder: hasOrder, contentTable: contentTable, path: path, db: db, dec: dec, books: map[int64]bookInfo{}, tocs: map[int64][]tocEntry{}}
	if err := lib.loadBooks(); err != nil {
		lib.close()
		return nil, err
	}
	// Validate several frames before replacing an existing connection.
	if err := lib.validateSample(); err != nil {
		lib.close()
		return nil, err
	}
	return lib, nil
}

func (l *library) close() {
	l.dec.Close()
	l.db.Close()
}

// text: תוכן שורה (מפוענח)
func (l *library) text(v []byte) (string, error) {
	if len(v) >= 4 && string(v[:4]) == string(zstdMagic) {
		l.mu.Lock()
		out, err := l.dec.DecodeAll(v, nil)
		l.mu.Unlock()
		if err != nil {
			return "", err
		}
		return string(out), nil
	}
	return string(v), nil
}

func (l *library) loadBooks() error {
	order := "id"
	if l.hasOrder {
		order = "coalesce(orderIndex,id)"
	}
	rows, err := l.db.Query("select id,title,coalesce(isBaseBook,0)," + order + " from book")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b bookInfo
		var base int
		if err := rows.Scan(&b.ID, &b.Title, &base, &b.Order); err != nil {
			return err
		}
		b.Base = base != 0
		l.books[b.ID] = b
	}
	if err := rows.Err(); err != nil {
		return err
	}
	acr := map[int64][]string{}
	if rows, err := l.db.Query("select bookId, term from book_acronym"); err == nil {
		for rows.Next() {
			var id int64
			var t string
			if rows.Scan(&id, &t) == nil {
				acr[id] = append(acr[id], t)
			}
		}
		rows.Close()
	}
	if len(l.books) == 0 {
		return errors.New("הקטלוג ריק")
	}
	l.indexBooks(acr)
	l.names = buildNames(l.books, acr)
	return nil
}

// lineText: הטקסט של שורות לפי מזהה (id → html)
func (l *library) lineTexts(ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	for len(ids) > 0 {
		n := min(len(ids), 400)
		args := make([]any, n)
		for i := range n {
			args[i] = ids[i]
		}
		rows, err := l.db.Query("select id, content from "+l.contentTable+" where id in (?"+strings.Repeat(",?", n-1)+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			var b []byte
			if err := rows.Scan(&id, &b); err != nil {
				rows.Close()
				return nil, err
			}
			text, err := l.text(b)
			if err != nil {
				rows.Close()
				return nil, err
			}
			out[id] = text
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		ids = ids[n:]
	}
	return out, nil
}

func (l *library) validateSample() error {
	var id int64
	var ref sql.NullString
	if err := l.db.QueryRow("select id,heRef from line where bookId is not null and lineIndex is not null limit 1").Scan(&id, &ref); err != nil {
		return errors.New("לא נמצאו שורות ספר תקינות במאגר")
	}
	rows, err := l.db.Query("select content from " + l.contentTable + " limit 8")
	if err != nil {
		return err
	}
	defer rows.Close()
	seen := false
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return err
		}
		if _, err := l.text(data); err != nil {
			return errors.New("לא ניתן לפענח טקסט במאגר שנבחר")
		}
		seen = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !seen {
		return errors.New("טבלת הטקסט ריקה. ודאו שהורדת הספרייה הושלמה.")
	}
	return nil
}
