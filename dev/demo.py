"""Package a self-contained, offline demonstration of the actual pane."""
from pathlib import Path
import re
root = Path(__file__).resolve().parents[1]
def get(name):
    return (root/name).read_text(encoding="utf-8")

pane = get("index.html").split("<body>")[1].split("</body>")[0]
js = [get("demo/adapter.js")]
for name in re.findall(r'<script src="([^"]+)"></script>',pane):
    js.append(re.sub(r"const SAMPLES = \[[^\]]*\]", "const SAMPLES = examples", get(name))
              .replace('run(init)()', 'run(async () => { await init(); await search(examples[0]) })()'))
html=get("demo/index.html").replace("/* PLUGIN */",get("style.css").replace("body {",".pane {").replace("height: 100vh;","height: 100%;"))
html=html.replace("<!-- PANEL -->",pane.split("<script")[0]).replace("<!-- SCRIPTS -->","\n".join("<script>\n"+s+"\n</script>" for s in js))
(root/"Preview.html").write_text(html,encoding="utf8",newline="\n")
