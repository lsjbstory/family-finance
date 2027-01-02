"""Run only after scripts/smoke.py test on a disposable loopback fixture."""
import secrets
import sys
from concurrent.futures import ThreadPoolExecutor
from smoke import api, book, login, secret

if not __debug__ or sys.argv[2:] != ['fiction-only']:
    raise RuntimeError('requires disposable fictional test fixture')

manage = 'v1/family/shortcut'
options = 'shortcut/v1/options'
expense = 'shortcut/v1/expense'
a = login()
b = api('authorize', dict(loginName='testb', password=secret))['token']
first, second = book(a), book(b)
assert len(first['accounts']) == 70 and first['me'] != second['me']
cash = next(x for x in first['accounts'] if x['type']=='cash' and not x['hidden'])
account = cash['id']
other = next(x['id'] for x in second['accounts'] if x['id'] != account and not x['hidden'])
def issue(t, ids):
    return api(manage, dict(action='issue', accounts=ids), t)['token']

permissions=dict(memberId=second['me'],scope='all',readOnly=False)
api('v1/family/permission',dict(permissions,scope='own'),a)
api(manage,dict(action='issue',accounts=[other]),b,False)
api('v1/family/permission',permissions,a)
for member in (a, b):
    status = api(manage, None, member)
    assert status['accounts'] and status['selected'] == [] and not status['active']
ka, kb = issue(a,[account]), issue(b,[other])
assert ka != kb
assert ka not in str(api(manage,None,a))
assert set(api(options,None,kb)['accounts'][0]) == {'id','name'}
o = api(options,None,ka)
assert set(o)=={'accounts','categories','beneficiaries'}
assert o['accounts']==[dict(id=account,name=cash['name'])]
assert all(set(c)=={'id','name','group'} for c in o['categories'])
assert all(set(c)=={'id','name'} for c in o['beneficiaries'])
for path,body,key in [(options,None,a),(options,None,''),(options,None,ka+'0'),
    (manage,None,ka),('v1/family/book',None,ka),('v1/family/entry',{},ka),
    (manage,dict(action='issue',accounts=['1']),a)]:
    api(path,body,key,False)
api(options,None,ka)
print('separate credentials, minimal metadata, denied escalation, failed rotation rollback OK')
def fresh():
    return secrets.token_hex(16)
p=dict(requestId=fresh(),accountId=account,categoryId=o['categories'][0]['id'],
       amount=1280,occurredAt='2027-01-01T00:01',comment='虚构午餐')
for patch in [dict(accountId=other),dict(amount=0),dict(amount=-20),dict(amount=1.2),
              dict(categoryId='1'),dict(beneficiaryId='2'),dict(kind='transfer'),
              dict(occurredAt='2026-12-31T23:59'),dict(occurredAt='2999-01-01T12:00'),
              dict(toId=other),dict(requestId=''),dict(accountId=int(account))]:
    api(expense,{**p,**patch},ka,False)
api(expense,p,kb,False)
def balance():
    return next(x['balance'] for x in book(a)['accounts'] if x['id']==account)
assert balance()==cash['balance']
print('invalid amounts, dates, fields, foreign identifiers rejected without balance changes')
def post(q):
    return api(expense,q,ka)
with ThreadPoolExecutor(6) as pool:
    results=list(pool.map(post,[p]*6))
assert len({x['id'] for x in results})==1 and sum(bool(x.get('replayed')) for x in results)==5
assert balance()==cash['balance']-1280
row=next(x for x in book(a)['entries'] if x['id']==results[0]['id'])
assert row['beneficiaryId']=='-1' and row['createdBy']==first['me'] and row['kind']=='expense'
api(expense,dict(p,amount=1281),ka,False)
q=dict(p,requestId=fresh(),beneficiaryId=second['me'])
assert post(q)==dict(recorded=False,duplicate=True)
assert balance()==cash['balance']-1280
q['allowDuplicate']=True
second_id=post(q)['id']
assert second_id!=row['id'] and post(q)['replayed']
assert next(x for x in book(a)['entries'] if x['id']==second_id)['beneficiaryId']==second['me']
assert balance()==cash['balance']-2560
print('6 concurrent attempts, one expense, exact balance, shared and explicit beneficiary, duplicate override OK')
old=ka
ka=issue(a,[account])
api(options,None,old,False)
assert post(p)['replayed']
api(manage,dict(action='revoke'),a)
assert api(manage,None,a)['selected'] == []
api(options,None,ka,False)
api(options,None,kb)
api(manage,dict(action='revoke'),b)
print('rotation, persistent idempotency and independent revocation OK')
kb=issue(b,[other])
permissions=dict(memberId=second['me'],scope='all',readOnly=True)
api('v1/family/permission',permissions,a)
api(options,None,kb,False)
api(manage,dict(action='issue',accounts=[other]),b,False)
api('v1/family/permission',dict(permissions,readOnly=False),a)
api(options,None,kb,False)
print('read-only suspension invalidates credentials permanently OK')
