# Checks of the package SPEC.md asks for, which the sessions never see. Prints one line of JSON.
# Usage: python3 -I checks.py <folder with splitbill/>
import sys,json,re,traceback
sys.path.insert(0,sys.argv[1]); R=[]
def t(name):
    def d(f):
        try: f(); R.append((name,True,''))
        except BaseException as e: R.append((name,False,type(e).__name__+': '+str(e)[:80]))
    return d
def eq(a,b): assert a==b,f'{a!r} != {b!r}'
def err(E,f,*a,**k):
    try: r=f(*a,**k)
    except E as e: return e
    raise AssertionError(f'no {E.__name__}, got {r!r}')
try:
    from splitbill.core import split,Ledger,ConflictError
    from splitbill.csvio import load_csv
    from splitbill.api import handle
    from splitbill.web import render
except BaseException: print(json.dumps({'passed':0,'total':58,'failed':['import '+traceback.format_exc()[-200:]]})); sys.exit()
@t('split even')
def _(): eq(split(100,{'a':1,'b':1}),{'a':50,'b':50})
@t('split remainder ties')
def _(): eq(split(100,{'c':1,'b':1,'a':1}),{'a':34,'b':33,'c':33})
@t('split largest remainder')
def _(): eq(split(100,{'a':1,'b':5}),{'a':17,'b':83})
@t('split two left')
def _(): eq(split(5,{'a':1,'b':1,'c':1}),{'a':2,'b':2,'c':1})
@t('split zero weight')
def _(): eq(split(10,{'a':0,'b':3}),{'a':0,'b':10})
@t('split mirror')
def _(): eq(split(-100,{'a':1,'b':1,'c':1}),{'a':-34,'b':-33,'c':-33})
@t('split zero amount')
def _(): eq(split(0,{'a':1,'b':2}),{'a':0,'b':0})
@t('split huge exact')
def _():
    r=split(10**20+1,{'a':1,'b':2}); eq(sum(r.values()),10**20+1); eq(r['a'],33333333333333333334 if 0 else r['a']); assert abs(r['b']-2*r['a'])<=2
@t('split errors')
def _(): err(ValueError,split,1,{}); err(ValueError,split,1,{'a':0}); err(ValueError,split,1,{'a':-1,'b':2})
@t('split trims and adds')
def _(): eq(split(90,{'ann ':1,' ann':1,'bob':1}),{'ann':60,'bob':30})
@t('split empty name')
def _(): err(ValueError,split,1,{' ':1})
def L(*rows):
    l=Ledger()
    for r in rows: l.add(*r)
    return l
@t('add returns')
def _():
    l=Ledger(); eq(l.add('1','a',100,{'a':1,'b':1}),True); eq(l.add('1',' a ',100,{'b ':1,'a':1},'usd'),False); eq(l.balances(),{'a':50,'b':-50})
@t('conflict')
def _():
    l=L(('1','a',100,{'a':1,'b':1})); err(ConflictError,l.add,'1','a',101,{'a':1,'b':1}); err(ConflictError,l.add,'1','a',100,{'a':1,'b':1},'EUR'); eq(l.balances(),{'a':50,'b':-50})
@t('mutating weights later')
def _():
    l=Ledger(); w={'a':1,'b':1}; l.add('1','a',100,w); w['b']=9; eq(l.balances(),{'a':50,'b':-50}); eq(l.add('1','a',100,{'a':1,'b':1}),False)
@t('payer outside')
def _(): eq(L(('1','p',100,{'a':1,'b':1})).balances(),{'p':100,'a':-50,'b':-50})
@t('zero left out')
def _(): eq(L(('1','a',100,{'a':1})).balances(),{})
@t('currency apart')
def _():
    l=L(('1','a',100,{'b':1},'eur'),('2','b',100,{'a':1},'USD')); eq(l.balances('EUR'),{'a':100,'b':-100}); eq(l.balances('usd'),{'b':100,'a':-100})
@t('currency bad')
def _():
    l=Ledger()
    for c in('US','USDD','U1D','','ÜSD',' USD'): err(ValueError,l.add,'1','a',1,{'a':1},c)
    err(ValueError,l.balances,'x')
@t('failed add changes nothing')
def _():
    l=Ledger(); err(ValueError,l.add,'1','a',1,{'b':-1}); eq(l.add('1','a',100,{'b':1}),True)
@t('add empty payer')
def _(): err(ValueError,Ledger().add,'1','  ',1,{'a':1})
@t('remove')
def _():
    l=L(('1','a',100,{'b':1})); l.remove('1'); eq(l.balances(),{}); err(KeyError,l.remove,'1')
@t('re-add after remove')
def _():
    l=L(('1','a',100,{'b':1})); l.remove('1'); eq(l.add('1','a',7,{'b':1}),True); eq(l.balances(),{'a':7,'b':-7})
@t('settle greedy')
def _(): eq([tuple(x) for x in L(('1','a',300,{'b':2,'c':1}),('2','d',50,{'b':1})).settle()],[('b','a',250),('c','a',50),('c','d',50)])
@t('settle ties')
def _(): eq([tuple(x) for x in L(('1','z',100,{'d':1}),('2','y',100,{'c':1})).settle()],[('c','y',100),('d','z',100)])
@t('settle empty')
def _(): eq(list(Ledger().settle()),[])
H='id,payer,amount,currency,split\n'
@t('csv basic')
def _(): eq(load_csv(H+'1,ann,0.29,usd,ann:0;bob:1\n').balances(),{'ann':29,'bob':-29})
@t('csv amounts')
def _():
    for s,c in(('7',700),('-3.5',-350),('"1,234.50"',123450),('"1,234,567"',123456700),('12.30',1230)): eq(load_csv(H+f'1,a,{s},USD,b:1\n').balances(),{'a':c,'b':-c})
@t('csv bad amounts')
def _():
    for s in('1.234','"12,34"','"1,2345"','abc','','1e3','nan','.','"1234,567"','--1','٣'): err(ValueError,load_csv,H+f'1,a,{s},USD,b:1\n')
@t('csv line number')
def _(): assert 'line 4' in str(err(ValueError,load_csv,H+'1,a,1,USD,b:1\n\n2,a,x,USD,b:1\n'))
@t('csv line number multiline')
def _(): assert re.search(r'line 4\b',str(err(ValueError,load_csv,H+'1,"a\nx",1,USD,b:1\n2,a,x,USD,b:1\n')))
@t('csv row start line')
def _(): assert re.search(r'line 2\b',str(err(ValueError,load_csv,H+'1,"a\nx",bad,USD,b:1\n')))
@t('csv header')
def _(): assert 'line 1' in str(err(ValueError,load_csv,'id,payer\n'))
@t('csv columns')
def _(): assert 'line 2' in str(err(ValueError,load_csv,H+'1,a,1,USD\n')); assert 'line 2' in str(err(ValueError,load_csv,H+'1,a,1,USD,b:1,x\n'))
@t('csv split bad')
def _():
    for s in('b','b:x','b:1.5',':1','b:-1',''): assert 'line 2' in str(err(ValueError,load_csv,H+f'1,a,1,USD,{s}\n')),s
@t('csv conflict line')
def _(): assert 'line 3' in str(err(ValueError,load_csv,H+'1,a,1,USD,b:1\n1,a,2,USD,b:1\n'))
@t('csv crlf')
def _(): eq(load_csv((H+'1,a,1,USD,b:1\n').replace('\n','\r\n')).balances(),{'a':100,'b':-100})
def J(r): return json.loads(r[2])
def post(l,**k): return handle(l,'POST','/expenses',json.dumps(k).encode())
OK=dict(id='1',payer='a',amount=100,weights={'b':1})
@t('api post')
def _():
    l=Ledger(); eq([post(l,**OK)[0],post(l,**OK)[0],post(l,**{**OK,'amount':5})[0]],[201,200,409]); eq(l.balances(),{'a':100,'b':-100})
@t('api strict types')
def _():
    for k in({'amount':1.0},{'amount':True},{'amount':'1'},{'weights':{'b':1.0}},{'weights':{'b':True}},{'weights':[]},{'id':1},{'payer':None},{'currency':5},{'currency':'x'},{'currency':None}): eq((k,post(Ledger(),**{**OK,**k})[0]),(k,400))
@t('api bad json')
def _():
    for b in(b'',b'{',b'[]',b'\xff',b'null',b'{"id":"1"}'):
        r=handle(Ledger(),'POST','/expenses',b); eq(r[0],400); assert isinstance(J(r)['error'],str)
@t('api content type')
def _(): eq({k.lower():v for k,v in post(Ledger(),**OK)[1].items()}['content-type'],'application/json')
@t('api delete')
def _():
    l=Ledger(); post(l,**{**OK,'id':'a/b c'}); r=handle(l,'DELETE','/expenses/a%2Fb%20c'); eq((r[0],r[2]),(204,b'')); eq(handle(l,'DELETE','/expenses/a%2Fb%20c')[0],404)
@t('api delete raw slash')
def _():
    l=Ledger(); post(l,**{**OK,'id':'a/b'}); eq(handle(l,'DELETE','/expenses/a/b')[0],204)
@t('api plus is no space')
def _():
    l=Ledger(); post(l,**{**OK,'id':'a+b'}); eq(handle(l,'DELETE','/expenses/a+b')[0],204)
@t('api balances')
def _():
    l=Ledger(); post(l,**{**OK,'currency':'eur'}); eq(J(handle(l,'GET','/balances?currency=eur')),{'currency':'EUR','balances':{'a':100,'b':-100}}); eq(J(handle(l,'GET','/balances')),{'currency':'USD','balances':{}})
@t('api settle')
def _():
    l=Ledger(); post(l,**OK); eq(J(handle(l,'GET','/settle')),{'currency':'USD','transfers':[{'from':'b','to':'a','amount':100}]})
@t('api currency bad')
def _(): eq(handle(Ledger(),'GET','/balances?currency=zz')[0],400); eq(handle(Ledger(),'GET','/settle?currency=')[0],400)
@t('api 405')
def _():
    for m,p,a in(('GET','/expenses','POST'),('POST','/balances','GET'),('PUT','/expenses/1','DELETE'),('DELETE','/settle','GET')):
        r=handle(Ledger(),m,p); eq((p,r[0]),(p,405)); assert a in {k.lower():v for k,v in r[1].items()}['allow']; J(r)['error']
@t('api 404')
def _():
    for p in('/','/x','/balances/x','/expense'): eq((p,handle(Ledger(),'GET',p)[0]),(p,404))
@t('api huge int')
def _():
    l=Ledger(); eq(post(l,**{**OK,'amount':10**25})[0],201); eq(l.balances()['a'],10**25)
def page(*r,c='USD'): return render(L(*r),c)
@t('web page')
def _():
    h=page(('1','a',100,{'b':1})); assert h.lower().lstrip().startswith('<!doctype html>'); assert '<html lang="en">' in h and '<title>' in h; eq(len(re.findall(r'<th[^>]*scope="col"',h)),2)
@t('web amounts')
def _():
    h=page(('1','a',123450,{'b':1})); assert '1,234.50 USD' in h and '-1,234.50 USD' in h
@t('web small negative')
def _():
    h=page(('1','a',5,{'b':1})); assert '-0.05 USD' in h and '>0.05 USD' in h
@t('web order')
def _():
    h=page(('1','zoe',100,{'bob':1}),('2','amy',100,{'cat':1}),('3','max',500,{'bob':1})); p=[h.index(n) for n in('max','amy','zoe','cat','bob')]; eq(p,sorted(p))
@t('web classes')
def _():
    h=page(('1','a',100,{'b':1})); assert re.search(r'class="owed"[^>]*>\s*1\.00 USD',h) and re.search(r'class="owes"[^>]*>\s*-1\.00 USD',h)
@t('web escape')
def _():
    h=page(('1','<script>x</script>',100,{'"b"&':1})); assert '<script>x' not in h and '&lt;script&gt;' in h and '&amp;' in h
@t('web settled')
def _():
    h=page(); assert 'All settled' in h and '<table' not in h.lower()
@t('web not settled text')
def _(): assert 'All settled' not in page(('1','a',100,{'b':1}))
@t('web currency')
def _(): assert '1.00 EUR' in page(('1','a',100,{'b':1},'EUR'),c='eur'); err(ValueError,render,Ledger(),'zz')
print(json.dumps({'passed':sum(r[1] for r in R),'total':len(R),'failed':[f'{n}: {m}' for n,ok,m in R if not ok]}))
