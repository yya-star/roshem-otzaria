"""Import recognition tables from the supplied Mekorot 1.2 tree, once at development time.
The checked-in snapshot is sufficient to build and run the plugin without that tree.
"""

from pathlib import Path
import sys, json, re

sys.path.insert(0, str(Path(sys.argv[1]) / "source/windows-exe-go/mekorot"))
from core import refparse as p, books, structured
from core.resolve import RefResolver
from core.named import NamedResolver

tables = {
    k: v
    for k, v in vars(p).items()
    if isinstance(v, dict) and v and all(isinstance(s, str) and isinstance(t, str) for s, t in v.items())
}
tables.update(
    parts=RefResolver.PART_HE,
    books=books.BOOK_NAMES,
    structured={k: v[0] for k, v in structured.BOOKS.items()},
)
patterns = {k: v.pattern for k, v in vars(p).items() if isinstance(v, re.Pattern)}
patterns.update({"CONT_" + k: v.pattern for k, v in p.RE_CONT.items()})
patterns.update({"UNIT_" + k: v.pattern for k, v in p._STRUCTURED})
finder = p._BOOK_FINDER
patterns.update(BOOK=finder.re_name.pattern, SEP=finder.re_sep.pattern, QUOTED=finder.re_numq.pattern)
patterns.update({"FIELD_" + k: v.pattern for k, v in finder.items})
patterns = {k: v.replace("(?P<", "(?<") for k, v in patterns.items()}


def titles(d):
    return {
        k: [s if isinstance(s, str) else s[0] for s in v] if isinstance(v, list) else [v]
        for k, v in d.items()
    }


specs = {
    k: titles(getattr(RefResolver, k))
    for k in ("COM_TITLES", "TUR_TITLES", "SIM_BOOK_TITLES", "RISHON_TITLES", "SEARCH_TITLES")
}
specs.update(
    named=titles(NamedResolver.NAMED_TITLES),
    books=titles({k: list(v[1]) for k, v in books.BOOKS.items()}),
)
data = dict(
    patterns=patterns,
    tables=tables,
    titles=specs,
    fields=[k for k, _ in finder.items],
    order=books.ORDER,
    main=sorted(books._MAIN),
    families={k: sorted(v) for k, v in p.FAMILY.items()},
    explicit=sorted(p.EXPLICIT_ONLY),
    needsKeyword=sorted(books._NEED_KEYWORD),
    needsTractate=[k for k, v in books.BOOKS.items() if v[2]],
)
out = Path(__file__).resolve().parents[1] / "helper/rules.json"
out.write_text(json.dumps(data, ensure_ascii=False, indent=2, sort_keys=True) + "\n", encoding="utf8")
print(len(patterns), "patterns", len(tables), "dictionaries")
