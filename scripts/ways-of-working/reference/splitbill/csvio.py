import csv,io,re
from .core import Ledger
def cents(s):
    m=re.fullmatch(r'(-?)([0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)(?:\.([0-9]{1,2}))?',s.strip())
    if not m: raise ValueError('bad amount')
    v=int(m[2].replace(',',''))*100+int((m[3] or '').ljust(2,'0')); return -v if m[1] else v
def load_csv(text):
    r=csv.reader(io.StringIO(text,newline=''),strict=True); l=Ledger(); at=1
    try:
        for i,row in enumerate(r):
            if i==0:
                if row!=['id','payer','amount','currency','split']: raise ValueError('bad header')
            elif row:
                if len(row)!=5: raise ValueError('wrong number of columns')
                w={}
                for p in row[4].split(';'):
                    n,x,v=p.rpartition(':')
                    if not x or not re.fullmatch(r'\s*[0-9]+\s*',v): raise ValueError('bad split')
                    w[n]=w.get(n,0)+int(v)
                l.add(row[0],row[1],cents(row[2]),w,row[3])
            at=r.line_num+1
        if at==1: raise ValueError('no header')
    except (ValueError,csv.Error) as e: raise ValueError(f'line {at}: {e}') from e
    return l
