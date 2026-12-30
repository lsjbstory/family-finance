"""Loopback only. Use with an empty isolated fixture database."""
import sys,json,base64,secrets
from pathlib import Path
from urllib.request import build_opener,ProxyHandler,Request,HTTPRedirectHandler
from urllib.error import HTTPError
class LocalOnly(HTTPRedirectHandler):
    def redirect_request(self,*args): return None
client=build_opener(ProxyHandler({}),LocalOnly())
port=int(sys.argv[1])
url=f'http://127.0.0.1:{port}/api/'
admin='Example-fake-admin-777'
changed='New-example-admin-456'
secret='Fake-test-only-2027'
def api(action,payload=None,token='',ok=True):
    headers={'Content-Type':'application/json','X-Timezone-Offset':'480'}
    if token:headers['Authorization']='Bearer '+token
    req=Request(url+action+'.json',None if payload is None else json.dumps(payload).encode(),headers)
    try:
        with client.open(req,timeout=12) as resp:data=json.load(resp)
    except HTTPError as e:data=json.load(e)
    assert data['success']==ok,(action,data.get('errorCode'),data.get('errorMessage'))
    return data.get('result')
def issue(user,name):
    return api('maintenance',dict(password=changed,action='issue',username=user,name=name))['temporary']
def activate(user,name,temp,passwd=secret,ok=True):
    return api('register',dict(username=user,nickname=name,email=user+'@family.invalid',password=passwd,language='zh-Hans',defaultCurrency='CNY',familyCode=temp,categories=[]),ok=ok)
def book(t):return api('v1/family/book',None,t)
def login():return api('authorize',dict(loginName='testa',password=secret))['token']
def run():
    assert api('maintenance',dict(password=admin,action='login'))['change']
    assert api('maintenance',dict(password=admin,action='issue',username='testa',name='测试甲'))['change']
    api('maintenance',dict(password=admin,action='rotate',new=changed))
    api('maintenance',dict(password=admin,action='login'),ok=False)
    print('maintenance rotation OK')
    temp=issue('testa','测试甲')
    activate('testa','测试甲',temp,'sixsix',False)
    activate('testa','测试甲',temp,temp,False)
    activate('testx','测试甲',temp,ok=False)
    t=activate('testa','测试甲',temp)['token']
    assert book(t)['admin']
    print('founder activated')
    b=issue('testb','测试乙')
    api('authorize',dict(loginName='testb',password=b),ok=False)
    t2=activate('testb','测试乙',b)['token']
    assert not book(t2)['admin']
    activate('testx','测试乙',b,ok=False)
    api('v1/family/member',dict(name='测试丙',scope='own'),t2,False)
    api('v1/family/member',dict(name='测试丙',scope='own'),t)
    for m in book(t)['members']:
        api('v1/family/real-name',dict(memberId=m['id'],realName=m['name']),t)
    api('v1/family/real-name',dict(memberId=book(t)['me'],realName='越权'),t2,False)
    print('member permissions OK')
    data=base64.b64encode(Path('testdata/family_opening.xlsx').read_bytes()).decode()
    q=dict(file=data,tidy=True)
    path='v1/family/opening'
    p=api(path,q,t)
    assert not p['Problems'] and p['Hidden']>0 and p['Preview'],(p['Problems'],p['Hidden'])
    q['confirm']=p['Preview']
    assert api(path,q,t)['Saved']
    assert api(path,q,t)['Problems']
    a=book(t)
    assert len(a['accounts'])==70
    assert len([c for c in a['classes'] if not c['hidden']])==93
    print('opening + categories OK')
    api('v1/users/profile/update',dict(nickname='测试新名'),t)
    verify()
def verify():
    a=book(login())
    assert any(m['id']==a['me'] and m['name']=='测试新名' and m['realName']=='测试甲' for m in a['members'])
    assert len(a['accounts'])==70
    print('nickname + persistence OK')
def upgrade(mode,root):
    import hashlib
    def digest(s):return hashlib.sha256(s.encode()).hexdigest()
    if mode=='prepare':
        key=secrets.token_hex(32)
        code=secrets.token_hex(20)
        for name,value in [('private/key',key),('storage/instance',digest(key)),('data/initialize',digest(code)),('code',code)]:
            (root/name).write_text(value)
        return
    if mode=='legacy':
        t=activate('testa','测试甲',(root/'code').read_text())['token']
        # Legacy versions stored the login name as the founder's member name.
        import io,zipfile
        stream=io.BytesIO()
        with zipfile.ZipFile('testdata/family_opening.xlsx') as src,zipfile.ZipFile(stream,'w',zipfile.ZIP_DEFLATED) as dst:
            for f in src.namelist():
                dst.writestr(f,src.read(f).replace('测试甲'.encode(),b'testa') if f.endswith('.xml') else src.read(f))
        data=base64.b64encode(stream.getvalue()).decode()
        api('v1/family/member',dict(name='测试乙',scope='own'),t)
        api('v1/family/member',dict(name='测试丙',scope='own'),t)
        q=dict(file=data)
        path='v1/family/opening'
        preview=api(path,q,t)
        assert not preview['Problems'],preview['Problems']
        q['confirm']=preview['Preview']
        assert api(path,q,t)['Saved']
    a=book(login())
    assert a['admin'] and len(a['accounts'])==70
    snapshot={k:sorted(json.dumps(x,sort_keys=True) for x in a[k]) for k in ('members','accounts','classes')}
    f=root/'before.json'
    if mode=='legacy':f.write_text(json.dumps(snapshot))
    else:
        assert snapshot==json.loads(f.read_text())
        print('Legacy upgrade: same login, role, members, accounts and categories OK')
if __name__=='__main__':
    if not __debug__:raise RuntimeError('Enable Python assertions')
    mode=sys.argv[2]
    if mode in ('prepare','legacy','compare'):upgrade(mode,Path(sys.argv[3]))
    elif mode=='verify':verify()
    elif mode=='test':run()
    else:raise ValueError(mode)
