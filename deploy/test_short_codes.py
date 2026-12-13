#!/usr/bin/env python3
"""Integration test against isolated backend/jump ports; never point at production."""
import concurrent.futures,json,urllib.request,urllib.error,time
B='http://127.0.0.1:28083';J='http://127.0.0.1:28082'
class NoRedirect(urllib.request.HTTPRedirectHandler):
 def redirect_request(self,*args,**kwargs):return None
op=urllib.request.build_opener(NoRedirect)
def request(base,path,method='GET',data=None):
 r=urllib.request.Request(base+path,method=method,data=json.dumps(data).encode() if data is not None else None,headers={'Content-Type':'application/json'})
 try:res=op.open(r,timeout=15)
 except urllib.error.HTTPError as e:res=e
 return res.status,res.headers,res.read()
def create(code='',**extra):
 payload={'shortKey':code,'fullUrl':'https://example.com/custom','expirationTime':0,**extra}
 status,headers,body=request(B,'/url','POST',payload)
 return status,json.loads(body)
def api(path,method='GET',data=None):
 s,h,b=request(B,path,method,data);d=json.loads(b);assert s==200 and d['code']==200,(s,d);return d.get('data')
assert request(J,'/Previously-Missing')[0]==404
s,d=create('Previously-Missing');assert s==200,(s,d)
a=d['data'];assert a['shortUrl']=='https://s.jokertest.eu.cc/Previously-Missing'
assert request(J,'/Previously-Missing')[0]==302
assert create('Previously-Missing')[0]==409
assert create('previously-missing')[0]==200
assert request(J,'/PREVIOUSLY-MISSING')[0]==404
for code in ['ab','bad/code','cacheDetail','ADMIN','a'*33,'中文短码',' space ']:assert create(code)[0]==400,code
assert create('BadURL',fullUrl='javascript:alert(1)')[0]==400
assert create('LongURL',fullUrl='https://example.com/?'+('a'*2100))[0]==400
print('PASS custom codes, case sensitivity, validation, missing-then-created and duplicate handling',flush=True)
with concurrent.futures.ThreadPoolExecutor(max_workers=12) as ex:
 results=list(ex.map(lambda _:create('Concurrent-Code')[0],range(12)))
assert results.count(200)==1 and results.count(409)==11,results
with concurrent.futures.ThreadPoolExecutor(max_workers=12) as ex:
 results=list(ex.map(lambda _:create(),range(30)))
assert all(s==200 for s,d in results),results
assert len({d['data']['shortKey'] for s,d in results})==30
print('PASS concurrent custom collision and 30 unique automatic codes',flush=True)
rows=api('/url/list?page=1&size=20&shortKey=Previously-Missing')['list'];assert len(rows)==1 and rows[0]['shortKey']=='Previously-Missing'
assert rows[0]['shortUrl']==a['shortUrl']
assert api('/url/'+str(a['id']))['shortUrl']==a['shortUrl']
api('/url/'+str(a['id']),'PUT',{'fullUrl':'https://example.com/updated','expirationTime':0,'isFrozen':1})
assert request(J,'/Previously-Missing')[0]==404
api('/url/'+str(a['id']),'PUT',{'fullUrl':'https://example.com/updated','expirationTime':0,'isFrozen':0})
s,h,b=request(J,'/Previously-Missing');assert s==302 and h['Location']=='https://example.com/updated'
api('/url/'+str(a['id']),'DELETE');assert request(J,'/Previously-Missing')[0]==404
assert create('Previously-Missing')[0]==409
assert create('Expired-Code',expirationTime=int(time.time())-1)[0]==200
assert request(J,'/Expired-Code')[0]==404
assert create('Frozen-Code',isFrozen=1)[0]==200
assert request(J,'/Frozen-Code')[0]==404
print('PASS exact search, full links, immediate edit/freeze/unfreeze/delete, tombstone reservation, expiry and create-frozen',flush=True)
