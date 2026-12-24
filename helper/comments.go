package main

import "encoding/json"

// One request per page, independent of how many different commentators a row has.
type linkedText struct {
	lineOut
	Book  int64  `json:"book"`
	Title string `json:"title"`
}
type commentsPage struct {
	Items []linkedText `json:"items"`
	More  bool         `json:"more"`
}

func (l *library) comments(raw json.RawMessage) (commentsPage, error) {
	var q struct {
		Book, Comm    int64
		Focus, Offset int
	}
	page := commentsPage{Items: []linkedText{}}
	if json.Unmarshal(raw, &q) != nil || q.Book <= 0 || q.Focus < 0 || q.Offset < 0 {
		return page, errNotFound
	}
	order := "x.comm,x.idx,x.id"
	args := []any{q.Book, q.Focus, q.Focus + 1, q.Book, q.Focus, q.Focus + 1, q.Comm, q.Comm}
	if l.hasOrder {
		order = "(select orderIndex from book where id=x.comm)," + order
	}
	if l.hasPreference {
		order = "coalesce((select min(position) from default_commentator where bookId=? and commentatorBookId=x.comm),2147483647)," + order
		args = append(args, q.Book)
	}
	args = append(args, pageSize+1, q.Offset)
	rows, err := l.db.Query("select x.id,x.comm,x.idx,l.heRef from ("+l.commentLinks()+`) x
 join line l on x.id=l.id where (?=0 or x.comm=?) order by `+order+" limit ? offset ?", args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		if len(ids) == pageSize {
			page.More = true
			break
		}
		var id int64
		var item linkedText
		var ref *string
		if err := rows.Scan(&id, &item.Book, &item.Index, &ref); err != nil {
			return page, err
		}
		if ref != nil {
			item.Ref = *ref
		}
		item.Title = l.books[item.Book].Title
		ids = append(ids, id)
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	rows.Close()
	texts, err := l.lineTexts(ids)
	if err != nil {
		return page, err
	}
	for i, id := range ids {
		page.Items[i].HTML = texts[id]
	}
	return page, nil
}
