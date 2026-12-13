#!/usr/bin/env python3
"""Offline migration. Stop writers first. Uses existing local MySQL Docker root credential.
Usage: python3 migrate_short_codes.py [database]. No existing rows are removed.
"""
import json,subprocess,sys,re
name=sys.argv[1] if len(sys.argv)>1 else 'short_link'
assert re.fullmatch(r'[a-zA-Z0-9_]+',name)
c=json.loads(subprocess.check_output(['docker','inspect','mysql-server']))[0]
env=dict(x.split('=',1) for x in c['Config']['Env'] if '=' in x)
def sql(query):
 r=subprocess.run(['docker','exec','-i','mysql-server','sh','-c','IFS= read -r MYSQL_PWD; export MYSQL_PWD; exec mysql -uroot --batch --skip-column-names'],input=env['MYSQL_ROOT_PASSWORD']+'\nUSE `'+name+'`;\n'+query,capture_output=True,text=True)
 if r.returncode:raise RuntimeError(r.stderr)
 return r.stdout.strip()
def encode(n):
 chars='0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ';s=''
 while n:s=chars[n%62]+s;n//=62
 return s or '0'
if not sql("SELECT COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='durl_url' AND COLUMN_NAME='short_code'"):
 sql('ALTER TABLE durl_url ADD COLUMN short_code VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NULL;')
rows=sql('SELECT id,short_num FROM durl_url WHERE short_code IS NULL;')
for row in rows.splitlines():
 ident,num=map(int,row.split('\t'));sql("UPDATE durl_url SET short_code='%s' WHERE id=%d AND short_code IS NULL;"%(encode(num),ident))
if sql('SELECT short_code FROM durl_url GROUP BY short_code HAVING COUNT(*)>1;'):raise RuntimeError('Duplicate legacy codes; resolve before enabling writers')
sql('ALTER TABLE durl_url MODIFY short_code VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL;')
if not sql("SELECT INDEX_NAME FROM information_schema.STATISTICS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='durl_url' AND COLUMN_NAME='short_code' AND NON_UNIQUE=0"):
 sql('CREATE UNIQUE INDEX UQE_durl_url_short_code ON durl_url(short_code);')
sql('UPDATE durl_short_num SET max_num=GREATEST(max_num,COALESCE((SELECT MAX(short_num) FROM durl_url),0)) WHERE id=1;')
print('Migration complete:',name,'backfilled',len(rows.splitlines()),'rows')
