from html import escape
from .core import cur
def render(l,currency='USD'):
    c=cur(currency); b=sorted(l.balances(c).items(),key=lambda x:(-x[1],x[0]))
    f=lambda v:f"{'-' if v<0 else ''}{abs(v)//100:,}.{abs(v)%100:02d} {c}"
    t='<table><tr><th scope="col">Name</th><th scope="col">Balance</th></tr>'+''.join(f'<tr><td>{escape(n)}</td><td class="{"owed" if v>0 else "owes"}">{f(v)}</td></tr>' for n,v in b)+'</table>' if b else '<p>All settled</p>'
    return f'<!doctype html><html lang="en"><head><title>Balances</title></head><body>{t}</body></html>'
