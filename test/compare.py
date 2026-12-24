"""Compare structured helper output from two builds on a shared synthetic catalogue."""
import json
from pathlib import Path
from subprocess import Popen, PIPE
import sys

forms = [
    "שבת כה", "שבת כג:", "יו״ד כג", "יוד כג", "עירובין כג", "פסחים כד:",
    "שבת כג. וכן בדף כד. עיין שם", "עירובין כד. (שם)", "ערובין מה.",
    "שו״ע יו״ד סימן כג סעיף ג וסעיף ד", "פנקס ניסוי יב ג", "פנקס ניסוי יב ד",
    "בראשית א, ב", "עיין שם", "שבת שלום ומבורך", "אין הפניה בפסקה הזאת",
    "ירושלמי ברכות פרק א הלכה ב", "רמב״ם הלכות שבת פרק ג הלכה ב והלכה ד",
    "בראשית 1:2", "📚 בְּרֵאשִׁית א, ב", "שבת כ״ה ע״ב", "שבת כה. עיין שם",
]
rules=json.loads((Path(__file__).resolve().parents[1]/'helper/rules.json').read_text(encoding='utf8'))
# Exercise all literal aliases embedded in the shared dictionaries.
aliases=sorted(set(name for table in rules['tables'].values() for name in table if name))
samples=forms+[name+" סימן כג" for name in aliases]+["בפסקה "+x+" וכן "+y for x in forms for y in forms]

def run(exe):
    p=Popen([exe],stdin=PIPE,stdout=PIPE,text=True,encoding='utf8')
    def call(method,**params):
        print(json.dumps(dict(id=1,method=method,params=params)),file=p.stdin,flush=True)
        result=json.loads(p.stdout.readline())
        assert 'result' in result,result
        return result['result']
    try:
        call('config',dbPath=str(Path(sys.argv[3]).resolve()))
        output=[]
        for method,offline in [('inspect',False),('inspect',True),('scan',False)]:
            for i in range(0,len(samples),120):
                output.append(call(method,paras=[dict(key=str(j),text=t) for j,t in enumerate(samples[i:i+120])],offline=offline))
        for q in forms:
            output.append(call('printed',query=q))
        return output
    finally:
        p.stdin.close()
        p.wait()

a,b=run(sys.argv[1]),run(sys.argv[2])
assert a==b, [i for i,x in enumerate(a) if b[i]!=x]
print('PASS 0.4 vs 0.5:',len(samples),'paragraphs x 3 paths (inspect, offline inspect, scan),',len(forms),'printed queries, identical structured results')
