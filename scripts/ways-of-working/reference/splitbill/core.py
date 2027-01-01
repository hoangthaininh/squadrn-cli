import re
class ConflictError(ValueError): pass
def name(n):
    n=n.strip()
    if not n: raise ValueError('empty name')
    return n
def cur(c):
    if not isinstance(c,str) or not re.fullmatch('[A-Za-z]{3}',c): raise ValueError('bad currency')
    return c.upper()
def norm(w):
    o={}
    for k,v in w.items():
        if v<0: raise ValueError('negative weight')
        o[name(k)]=o.get(name(k),0)+v
    if not sum(o.values()): raise ValueError('no weights')
    return o
def split(a,w):
    w=norm(w)
    if a<0: return {k:-v for k,v in split(-a,w).items()}
    t=sum(w.values()); r={k:a*v//t for k,v in w.items()}
    for k in sorted(w,key=lambda k:(-(a*w[k]%t),k))[:a-sum(r.values())]: r[k]+=1
    return r
class Ledger:
    def __init__(s): s.e={}
    def add(s,id,payer,amount,weights,currency='USD'):
        x=(name(payer),amount,norm(weights),cur(currency))
        if id in s.e:
            if s.e[id]==x: return False
            raise ConflictError('conflict')
        s.e[id]=x; return True
    def remove(s,id): del s.e[id]
    def balances(s,currency='USD'):
        c=cur(currency); b={}
        for p,a,w,k in s.e.values():
            if k!=c: continue
            b[p]=b.get(p,0)+a
            for n,v in split(a,w).items(): b[n]=b.get(n,0)-v
        return {k:v for k,v in b.items() if v}
    def settle(s,currency='USD'):
        b=s.balances(currency); o=[]
        while b:
            d=min(b,key=lambda k:(b[k],k)); c=min(b,key=lambda k:(-b[k],k)); m=min(-b[d],b[c]); o.append((d,c,m)); b[d]+=m; b[c]-=m; b={k:v for k,v in b.items() if v}
        return o
