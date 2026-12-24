// החלק המקומי של התוסף "מקורות מאוצריא": קורא את המאגר של אוצריא (לקריאה בלבד) ועונה לדף התוסף.
// כתביא מריצה אותו ושולחת בקשות JSON בשורות דרך stdin; התשובות – דרך stdout (ראו examples/plugins/README.md).
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
)

var errNotFound = errors.New("לא נמצא")

type request struct {
	ID     int64           `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type server struct {
	mu     sync.Mutex
	lib    *library
	dbPath string // מההגדרות של התוסף ("" – לפי אוצריא)
}

// library: המאגר, נפתח בבקשה הראשונה (או מחדש כשהנתיב בהגדרות השתנה)
func (s *server) library() (*library, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lib != nil {
		return s.lib, nil
	}
	p, tried := findDB(s.dbPath)
	if p == "" {
		msg := "המאגר של אוצריא לא נמצא. אפשר לבחור אותו בהגדרות התוסף."
		if len(tried) > 0 {
			msg += " נבדק: " + strings.Join(tried, "; ")
		}
		return nil, errors.New(msg)
	}
	lib, err := openLibrary(p)
	if err != nil {
		return nil, err
	}
	s.lib = lib
	return lib, nil
}

func (s *server) handle(method string, raw json.RawMessage) (any, error) {
	switch method {
	case "pick":
		return pickDatabase()
	case "scan", "inspect":
		return s.scanRequest(raw, method == "inspect")
	}
	if method == "config" {
		var q struct{ DBPath string }
		if err := json.Unmarshal(raw, &q); err != nil {
			return nil, err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		path, _ := findDB(q.DBPath)
		if q.DBPath != s.dbPath || s.lib == nil || s.lib.path != path {
			if path == "" {
				return nil, errors.New("לא נמצא מאגר אוצריא. יש לבחור קובץ או תיקייה קיימים.")
			}
			lib, err := openLibrary(path)
			if err != nil {
				return nil, err
			}
			if s.lib != nil {
				s.lib.close()
			}
			s.lib = lib
		}
		s.dbPath = q.DBPath
		return true, nil
	}
	lib, err := s.library()
	if err != nil {
		return nil, err
	}
	switch method {
	case "printed":
		var q struct{ Query string }
		if err := json.Unmarshal(raw, &q); err != nil {
			return nil, err
		}
		return lib.printed(q.Query)
	case "catalog", "toc":
		var q struct {
			Book   int64
			Query  string
			Offset int
			Near   *int
		}
		if err := json.Unmarshal(raw, &q); err != nil {
			return nil, err
		}
		if method == "catalog" {
			q.Book = 0
		} else if q.Book <= 0 {
			return nil, errNotFound
		}
		if q.Near != nil && q.Book > 0 && q.Query == "" {
			return lib.pageAround(q.Book, *q.Near)
		}
		return lib.page(q.Book, q.Query, q.Offset)
	case "status":
		return lib.diagnostics(s.dbPath != ""), nil
	case "comments":
		return lib.comments(raw)
	case "restore":
		return lib.restore(raw)
	case "open":
		var q struct {
			Book int64
			Line int
		}
		if err := json.Unmarshal(raw, &q); err != nil {
			return nil, err
		}
		return lib.open(q.Book, q.Line)
	case "commentary":
		var q struct {
			Book, Comm      int64
			From, To, Focus int
		}
		q.Focus = -1
		if err := json.Unmarshal(raw, &q); err != nil {
			return nil, err
		}
		return lib.commentary(q.Book, q.Comm, q.From, q.To, q.Focus)
	}
	return nil, errors.New("פעולה לא מוכרת: " + method)
}

func main() {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 64<<10), 64<<20)
	out := json.NewEncoder(os.Stdout)
	var outMu sync.Mutex
	s := &server{}
	var wg sync.WaitGroup
	// Bound the number of simultaneous scans, even on a long document.
	slots := make(chan struct{}, 4)
	for in.Scan() {
		var q request
		if json.Unmarshal(in.Bytes(), &q) != nil {
			continue
		}
		// Configuration changes must not close a database while a request is using it.
		if q.Method == "config" {
			wg.Wait()
		}
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			rep := map[string]any{"id": q.ID}
			if res, err := s.handle(q.Method, q.Params); err != nil {
				rep["error"] = friendly(err)
			} else {
				rep["result"] = res
			}
			outMu.Lock()
			out.Encode(rep)
			outMu.Unlock()
		}()
		if q.Method == "config" {
			wg.Wait()
		}
	}
	wg.Wait()
	if s.lib != nil {
		s.lib.close()
	}
}
