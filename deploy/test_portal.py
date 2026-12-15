"""Integration against isolated localhost test services only."""
from concurrent.futures import ThreadPoolExecutor
import secrets, time, requests

public='https://s.jokertest.eu.cc'
admin='https://s-admin.jokertest.eu.cc'
def call(path, data=None, cookie='', method=None, expect=200, staff=False):
    addr='http://127.0.0.1:28085/members/api/' if staff else 'http://127.0.0.1:28084/app/api/'
    headers={'Origin':admin if staff else public,'X-ShortLink':'1','Cookie':cookie}
    if staff: headers['X-Admin']='test'
    result=requests.request(method or ('POST' if data else 'GET'),addr+path,json=data,headers=headers,timeout=8)
    if expect is None: return result.status_code
    assert result.status_code==expect,(path,result.status_code,result.text[:160])
    if path in ('register','login') and expect==200:
        return result.headers['Set-Cookie'].split(';')[0]
    return result.json()
def manage(path,data=None,expect=200):
    return call(path,data,staff=True,expect=expect)
def generate(kind='invite',n=1):
    return manage('invite' if kind=='invite' else 'redeem',dict(action='generate',kind=kind,count=1,quantity=n))['codes'][0]
def key():return secrets.token_hex(10)
def race(fn,n=6):
    with ThreadPoolExecutor(n) as pool:
        codes=list(pool.map(fn,range(n)))
    assert codes.count(200)==1 and codes.count(409)==n-1,codes
def jump(code,status):
    r=requests.get('http://127.0.0.1:28082/'+code,allow_redirects=False)
    assert r.status_code==status,(code,status,r.status_code)
pw=key()
def registration(inv):return dict(username=key(),password=pw,inviteCode=inv)
call('register',registration(''),expect=422)
void=generate()
vid=manage('invite')['rows'][0]['id']
manage('invite',dict(action='void',id=int(vid)))
call('register',registration(void),expect=409)
inv=generate()
race(lambda i:call('register',registration(inv),expect=None))
a,b=registration(generate()),registration(generate())
ca=call('register',a)
call('register',dict(b,username=a['username']),expect=409)
cb=call('register',b)
def balances(c):return call('me',cookie=c)['balances']
assert balances(ca)['trial']==1 and abs(balances(ca)['until']-time.time()-1209600)<3
print('PASS invite required, void, concurrent use, duplicate username rollback, registration 14d')
def create(mode='random',term='permanent',code=''):
    return dict(mode=mode,term=term,target='https://example.org/demo',customCode=code,remark='中文测试',requestId=key())
def redeem(c,k,n):
    payload=dict(code=generate(k,n),requestId=key())
    v=call('redeem',payload,c)
    assert v['delta']==n and call('redeem',payload,c)['balances']==v['balances']
    return v
call('links',create(),ca,expect=409)
assert balances(ca)['trial']==1
rd=generate('random')
race(lambda i:call('redeem',dict(code=rd,requestId=key()),ca,expect=None))
assert balances(ca)['random']==1
call('links',create('custom',code=key()),ca,expect=409)
race(lambda i:call('links',create(),ca,expect=None))
assert balances(ca)['random']==0 and balances(ca)['trial']==1
assert len(call('links',cookie=ca)['rows'])==1
assert len(manage('logs?q='+a['username'])['rows'])==3
print('PASS concurrent redemption, last-unit consumption, correct ledger, no fallback')
redeem(ca,'custom',1)
redeem(ca,'custom',2)
assert balances(ca)['custom']==3
call('links',create(),ca,expect=409)
trial=create('custom','trial_7d',key())
v=call('links',trial,ca)
assert abs(v['expires']-time.time()-604800)<3 and v['kind']=='trial'
assert call('links',trial,ca)['id']==v['id']
call('links',dict(trial,remark='changed'),ca,expect=409)
assert call('links',create(term='trial_7d'),ca,expect=409)['error']=='TRIAL_USED'
assert call('links',create('custom',code=trial['customCode']),ca,expect=409)['error']=='CODE_TAKEN'
assert balances(ca)['custom']==3
long=call('links',create('custom',code=key()),ca)
assert long['expires']==0 and balances(ca)['custom']==2
assert call('links',create(term='trial_7d'),cb)['kind']=='trial'
assert call('links',create('custom','trial_7d',key()),cb,expect=409)['error']=='TRIAL_USED'
call('links',dict(create(),target=public+'/abc'),ca,expect=422)
assert len(call('links',cookie=cb)['rows'])==1
print('PASS four combinations, expiry, replay, conflict rollback, independence, ownership')
path='links/'+str(v['id'])
code=trial['customCode']
jump(code,302)
call(path,dict(disabled=True),cb,'PATCH',404)
call(path,dict(disabled=True),ca,'PATCH')
jump(code,404)
call(path,dict(disabled=False,remark='已恢复'),ca,'PATCH')
jump(code,302)
assert call('links?q=已恢复',cookie=ca)['rows'][0]['url']==v['url']
call(path,{},ca,'DELETE')
jump(code,404)
call('links',create('custom',code=code),ca,expect=409)
assert balances(ca)['custom']==2
uid=int(manage('users?q='+a['username'])['rows'][0]['id'])
def adjust(n):
    return dict(action='adjust',kind='custom',id=uid,quantity=n,remark='测试',requestId=key())
manage('users',adjust(-3),409)
manage('users',adjust(-2))
assert balances(ca)['custom']==0
manage('users',dict(action='freeze',frozen=True,id=uid))
call('me',cookie=ca,expect=401)
call('login',dict(username=a['username'],password=pw),expect=403)
jump(long['url'].split('/')[-1],302)
manage('users',dict(action='freeze',frozen=False,id=uid))
ca=call('login',dict(username=a['username'],password=pw))
assert balances(ca)['random']==balances(ca)['custom']==balances(ca)['trial']==0
call('logout',{},ca,'POST')
call('me',cookie=ca,expect=401)
print('PASS stop/resume/delete, no refund, manual adjustment, freeze/session revocation, zero balance login')
