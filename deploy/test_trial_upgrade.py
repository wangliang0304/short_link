"""Disposable localhost services only; includes existing portal regression checks."""
from test_portal_edges import *

for mode in ('random','custom'):
    info=registration(generate())
    owner=call('register',info)
    trial=call('links',create(mode,'trial_7d',key() if mode=='custom' else ''),owner)
    path='links/'+str(trial['id'])+'/permanent'
    wrong='custom' if mode=='random' else 'random'
    redeem(owner,wrong,1)
    before=balances(owner)
    denied=call(path,{},owner,'POST',expect=409)
    assert denied['requiredQuota']==mode and balances(owner)==before
    call(path,{},cb,'POST',expect=404)
    redeem(owner,mode,1)
    # Expired trials are eligible, but neither deletion nor admin freeze is bypassed.
    sql(f"UPDATE durl_url SET expiration_time=UNIX_TIMESTAMP()-1,is_frozen=1 WHERE id={trial['id']}")
    call(path,{},owner,'POST',expect=409)
    assert balances(owner)[mode]==1
    sql(f"UPDATE durl_url SET is_frozen=0,is_disabled=1 WHERE id={trial['id']}")
    # Force a failure after debit/update to prove transaction rollback.
    sql("ALTER TABLE durl_quota_log ADD CONSTRAINT reject_upgrade CHECK (request_id <> 'permanent-"+str(trial['id'])+"')")
    try:
        call(path,{},owner,'POST',expect=500)
        assert balances(owner)[mode]==1
        assert int(sql(f"SELECT expiration_time FROM durl_url WHERE id={trial['id']}"))!=0
    finally:
        sql('ALTER TABLE durl_quota_log DROP CHECK reject_upgrade')
    with ThreadPoolExecutor(6) as pool:
        results=list(pool.map(lambda _:call(path,{},owner,'POST'),range(6)))
    assert sum(x['charged'] for x in results)==1
    assert all(x['url']==trial['url'] and x['expires']==0 for x in results)
    assert balances(owner)[mode]==0 and balances(owner)[wrong]==1
    logs=manage('logs?q='+info['username'])['rows']
    assert len([x for x in logs if x['reason']=='体验短链转为长期'])==1
    row=call('links',cookie=owner)['rows'][0]
    assert row['full_url']=='https://example.org/demo' and int(row['is_disabled'])==1
    assert row['short_code']==trial['url'].split('/')[-1]
    jump(row['short_code'],404)
    call('links/'+str(trial['id']),dict(disabled=False),owner,'PATCH')
    jump(row['short_code'],302)
    assert call(path,{},owner,'POST')['charged']==False
    call('links/'+str(trial['id']),{},owner,'DELETE')
    call(path,{},owner,'POST',expect=404)
# A permanent link created directly is not eligible.
call('links/'+str(long['id'])+'/permanent',{},c,'POST',expect=409)
print('PASS trial upgrade: independent quotas, ownership, expiry, freeze, rollback, concurrent retries, one ledger debit, stable URL, disabled state, deletion')
