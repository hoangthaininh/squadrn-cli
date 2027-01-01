import json
from urllib.parse import unquote,parse_qs
from .core import ConflictError,cur
def handle(l,method,target,body=b''):
    def j(s,o,**h): return s,{'Content-Type':'application/json',**h},json.dumps(o).encode()
    path,_,q=target.partition('?')
    if path=='/expenses': ok='POST'
    elif path.startswith('/expenses/') and len(path)>10: ok='DELETE'
    elif path in('/balances','/settle'): ok='GET'
    else: return j(404,{'error':'not found'})
    if method!=ok: return j(405,{'error':'method not allowed'},Allow=ok)
    try:
        if ok=='DELETE':
            try: l.remove(unquote(path[10:]))
            except KeyError: return j(404,{'error':'no such expense'})
            return 204,{},b''
        if ok=='GET':
            c=cur(parse_qs(q,keep_blank_values=True).get('currency',['USD'])[0])
            if path=='/balances': return j(200,{'currency':c,'balances':l.balances(c)})
            return j(200,{'currency':c,'transfers':[{'from':a,'to':b,'amount':n} for a,b,n in l.settle(c)]})
        d=json.loads(body)
        if type(d) is not dict or type(d.get('id')) is not str or type(d.get('payer')) is not str or type(d.get('amount')) is not int or type(d.get('weights')) is not dict or any(type(v) is not int for v in d['weights'].values()): raise ValueError('invalid expense')
        return j(201 if l.add(d['id'],d['payer'],d['amount'],d['weights'],d.get('currency','USD')) else 200,{'id':d['id']})
    except ConflictError as e: return j(409,{'error':str(e)})
    except ValueError as e: return j(400,{'error':str(e)})
