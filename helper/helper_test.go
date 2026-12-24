// בדיקות: מפתח ההפניה וגימטריה מול הקוד המקורי (testdata/refkey.json), מיקומי UTF-16,
// ועם המאגר של אוצריא אם הוא במחשב – זיהוי מראי מקומות, פתיחת מקור ומפרש
package main

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"
)

func TestRefKeyAndGem(t *testing.T) {
	var fx struct {
		Keys [][3]string
		Gem  [][2]any
	}
	b, _ := os.ReadFile("testdata/refkey.json")
	if err := json.Unmarshal(b, &fx); err != nil {
		t.Fatal(err)
	}
	for _, c := range fx.Keys {
		k := refKeyOf(c[0])
		h, _ := strconv.ParseInt(c[2], 10, 64)
		if k != c[1] || hashKey(k) != h {
			t.Errorf("%q: key %q hash %d, want %q %d", c[0], k, hashKey(k), c[1], h)
		}
	}
	for _, c := range fx.Gem {
		if g := gem(c[0].(string)); g != int(c[1].(float64)) {
			t.Errorf("gem(%q) = %d, want %v", c[0], g, c[1])
		}
	}
	for n, want := range map[int]string{242: "רמב", 15: "טו", 16: "טז", 115: "קטו", 949: "תתקמט", 1: "א"} {
		if heb(n) != want {
			t.Errorf("heb(%d) = %q", n, heb(n))
		}
	}
}

func TestTokenizeUTF16(t *testing.T) {
	// תו מחוץ לטווח הבסיסי (😀 – שתי יחידות UTF-16) לפני המילה
	toks := tokenize("😀 שו״ע או״ח סי׳ רמב.")
	if toks[0].text != "😀" || toks[1].start != 3 || toks[1].text != `שו"ע` || toks[3].text != "סי'" || toks[4].text != "רמב" || toks[5].text != "." {
		t.Fatalf("%+v", toks)
	}
}

func TestWithOtzaria(t *testing.T) {
	p, _ := findDB(os.Getenv("OTZARIA_DB"))
	if p == "" {
		t.Skip("אין מאגר של אוצריא במחשב")
	}
	lib, err := openLibrary(p)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.close()
	text := `עיין שו״ע או״ח סי׳ רמב סעיף א, ובמ״ב שם ס״ק ג. וכן בברכות ב. ובבראשית א, א; וברמב"ם הל׳ שבת פ"א ה"ב. ` +
		`ובמשנה ברורה סימן רמב ס"ק ג. ושו"ע רמב א. ותוס׳ ברכות ב: ד"ה מאימתי. או"ח פ"א. ברכות השחר ושבת שלום`
	want := []string{"שולחן ערוך, אורח חיים, רמב, א", "ברכות, דף ב.", "בראשית, א, א", "משנה תורה, הלכות שבת, א, ב",
		"משנה ברורה,  רמב, ג", "תוספות על ברכות, דף ב:", "שולחן ערוך, אורח חיים, סימן פא"}
	got := lib.scan(text)
	if len(got) != len(want) {
		t.Fatalf("found %d: %+v", len(got), got)
	}
	for i, f := range got {
		if f.Ref != want[i] {
			t.Errorf("%d: %q, want %q", i, f.Ref, want[i])
		}
	}
	// "ובמשנה ברורה" – הסימון מתחיל אחרי אותיות השימוש
	if r := []rune(text); string(r[got[4].Start:got[4].Start+4]) != "משנה" {
		t.Errorf("prefix kept: %q", string(r[got[4].Start:got[4].End]))
	}
	// בלי גרשיים ובלי שם הספר: חלק של שולחן ערוך; ראשי תיבות בלי גרשיים; אותיות שימוש לפני שם שגם הוא שם של ספר
	cases := map[string]string{
		"עיין אוח כד":                  "שולחן ערוך, אורח חיים, סימן כד",
		"באורח חיים כד ס\"א":           "שולחן ערוך, אורח חיים, כד, א",
		"יוד קפב":                      "שולחן ערוך, יורה דעה, סימן קפב",
		"חומ רמא":                      "שולחן ערוך, חושן משפט, סימן רמא",
		"והרמבם הלכות שבת פ\"א ה\"ב":   "משנה תורה, הלכות שבת, א, ב",
		"והרמב\"ם הלכות שבת פ\"א ה\"ב": "משנה תורה, הלכות שבת, א, ב",
		"אורח לבית":                    "",
		"ראיתי יוד אחת":                "",
	}
	for in, ref := range cases {
		g := lib.scan(in)
		if (ref == "" && len(g) != 0) || (ref != "" && (len(g) != 1 || g[0].Ref != ref)) {
			t.Errorf("%q: %+v, want %q", in, g, ref)
		}
	}
	pas, err := lib.open(got[0].Book, got[0].Line)
	if err != nil || pas.Heading != "סימן רמב" || len(pas.Lines) == 0 || len(pas.Commentary) == 0 {
		t.Fatalf("open: %v %+v", err, pas)
	}
	var mb int64
	for _, c := range pas.Commentary {
		if c.Title == "משנה ברורה" {
			mb = c.Book
		}
	}
	cs, err := lib.commentary(pas.Book, mb, pas.Lines[0].Index, pas.Lines[len(pas.Lines)-1].Index+1, pas.Focus)
	if err != nil || len(cs) == 0 {
		t.Fatalf("commentary: %v %d", err, len(cs))
	}
}
