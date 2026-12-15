"""Run only with the disposable sl-v1-testdb container and its test client config."""
import subprocess
from test_portal import *

def sql(q):
    return subprocess.check_output(['docker','exec','sl-v1-testdb','mysql','--defaults-extra-file=/tmp/db.cnf','-N','-e',q],text=True).strip()

new=registration(generate())
c=call('register',new)
uid=int(manage('users?q='+new['username'])['rows'][0]['id'])
sql(f'UPDATE durl_user SET trial_expired_at=UNIX_TIMESTAMP() WHERE id={uid}')
assert call('links',create(term='trial_7d'),c,expect=409)['error']=='TRIAL_EXPIRED'
sql(f'UPDATE durl_user SET trial_expired_at=UNIX_TIMESTAMP()+2 WHERE id={uid}')
v=call('links',create(term='trial_7d'),c)
code=v['url'].split('/')[-1]
assert v['expires']>time.time()+604790
sql(f"UPDATE durl_url SET expiration_time=UNIX_TIMESTAMP()+2 WHERE id={v['id']}")
jump(code,302)
time.sleep(2.05)
jump(code,404)
redeem(c,'random',1)
req=create()
# Force a late allocation failure after debit on the isolated test database.
sql('UPDATE durl_short_num SET id=2 WHERE id=1')
try:
    call('links',req,c,expect=500)
    assert balances(c)['random']==1
    assert len(manage('logs?q='+new['username'])['rows'])==3
finally:
    sql('UPDATE durl_short_num SET id=1 WHERE id=2')
long=call('links',req,c)
sql(f"UPDATE durl_url SET is_frozen=1 WHERE id={long['id']}")
call('links/'+str(long['id']),dict(disabled=False),c,'PATCH')
jump(long['url'].split('/')[-1],404)
print('PASS expiry boundary, independent clocks, rollback after debit, admin freeze precedence')
