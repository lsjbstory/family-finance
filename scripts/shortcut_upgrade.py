"""Verify an existing fictional grant across a 1.1 or 1.2 to 1.3 application swap."""
import sys
from smoke import api, book, login
if not __debug__ or sys.argv[2:] not in (['before','fiction-only'], ['after','fiction-only']):
    raise RuntimeError('requires isolated fixture')
token = login()
manage = 'v1/family/shortcut'
cash = next(x['id'] for x in book(token)['accounts'] if x['type']=='cash' and not x['hidden'])
if sys.argv[2]=='before':
    api(manage, dict(action='issue', accounts=[cash]), token)
status = api(manage, None, token)
assert status['active'] and status['selected']==[cash]
if sys.argv[2]=='after':
    api(manage, dict(action='revoke'), token)
    assert api(manage, None, token)['selected']==[]
print('Existing authorization', sys.argv[2], 'upgrade OK')
