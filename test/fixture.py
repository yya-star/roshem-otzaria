"""Generate a synthetic Otzaria-compatible database containing test labels only."""

import sqlite3, sys
from pathlib import Path


def create(path, compressed=True, count=8372):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    if path.exists():
        raise FileExistsError(path)
    db = sqlite3.connect(path)
    db.executescript("""
    CREATE TABLE book(id INTEGER PRIMARY KEY,title TEXT,isBaseBook INTEGER);
    CREATE TABLE line(id INTEGER PRIMARY KEY,bookId INTEGER,lineIndex INTEGER,heRef TEXT,content TEXT);
    CREATE INDEX li ON line(bookId,lineIndex);
    CREATE TABLE tocText(id INTEGER PRIMARY KEY,text TEXT);
    CREATE TABLE tocEntry(bookId INTEGER,textId INTEGER,lineId INTEGER,level INTEGER);
    CREATE TABLE book_acronym(bookId INTEGER,term TEXT);
    CREATE TABLE line_ref(bookId INTEGER,lineIndex INTEGER,refKeyHash INTEGER);
    CREATE TABLE connection_type(id INTEGER,name TEXT);
    CREATE TABLE link(sourceLineId INTEGER,targetLineId INTEGER,targetBookId INTEGER,connectionTypeId INTEGER,targetLineIndex INTEGER);
    INSERT INTO connection_type VALUES(1,'COMMENTARY');
    INSERT INTO book VALUES(1,'שבת',1),(2,'עירובין',1),(3,'פסחים',1),(4,'שולחן ערוך, יורה דעה',1),(5,'פירוש ניסוי על שבת',0),(6,'ספר בדיקה',1);
    INSERT INTO link VALUES(101,501,5,1,1),(501,101,1,1,1);
    INSERT INTO book_acronym VALUES(4,'יו"ד');
    """)
    if compressed:
        import zstandard as z

        db.executescript(
            "CREATE TABLE zstd_dict(dict BLOB);CREATE TABLE line_content(id INTEGER PRIMARY KEY,content BLOB);ALTER TABLE book ADD COLUMN orderIndex INTEGER DEFAULT 0;"
        )
        zd = z.train_dictionary(
            1024, [("טעינת טקסט מלאכותי לבדיקות " + str(i)).encode() for i in range(200)]
        )
        encoder = z.ZstdCompressor(dict_data=zd)
        db.execute("INSERT INTO zstd_dict VALUES(?)", (zd.as_bytes(),))
    db.executemany(
        "INSERT INTO book(id,title,isBaseBook) VALUES(?,?,1)",
        ((k, "כותרת ניסוי " + str(k)) for k in range(7, count + 1)),
    )

    def row(book, n, text, ref=None, heading=False):
        k = book * 100 + n
        db.execute("INSERT INTO line VALUES(?,?,?,?,?)", (k, book, n, ref, "" if compressed else text))
        if compressed:
            db.execute("INSERT INTO line_content VALUES(?,?)", (k, encoder.compress(text.encode())))
        if heading:
            db.execute("INSERT INTO tocText VALUES(?,?)", (k, text))
            db.execute("INSERT INTO tocEntry VALUES(?,?,?,1)", (book, k, k))

    for b, title, parts in [
        (1, "שבת", ["כג.", "כג:", "כד.", "כה.", "כה:"]),
        (2, "עירובין", ["כג.", "כד.", "כד:", "מד.", "מה."]),
        (3, "פסחים", ["כד."]),
        (4, "שולחן ערוך, יורה דעה", ["כג"]),
    ]:
        for i, part in enumerate(parts):
            head = ("סימן " if b == 4 else "דף ") + part
            row(b, i * 10, head, heading=True)
            for j in (1, 2):
                row(
                    b,
                    i * 10 + j,
                    "<strong>דֻּגְמָה</strong> " + str(i * 10 + j) + "<script>bad()</script>",
                    title + ", " + head + " " + str(j),
                )
    row(5, 1, "טקסט פירוש לדוגמה", "פירוש ניסוי א")
    row(6, 0, "בדיקה", "בדיקה א")
    db.execute("update book set title='פירוש שני', isBaseBook=0 where id=7")
    db.execute("insert into link values(701,101,1,1,1)")
    row(7, 1, "בדיקת קישור הפוך", "פירוש שני א")
    db.execute("update book set title='פנקס ניסוי' where id=8")
    row(8, 0, "איתור משלים ראשון", "פנקס ניסוי, פרק י״ב, סעיף ג")
    row(8, 1, "כפול ראשון", "פנקס ניסוי, פרק יב, סעיף ד")
    row(8, 2, "כפול שני", "פנקס ניסוי, פרק י״ב, סעיף ד")
    db.commit()
    db.close()


if __name__ == "__main__":
    create(sys.argv[1], "--plain" not in sys.argv)
