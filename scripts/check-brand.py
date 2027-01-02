"""Check the release files and, optionally, the local disposable container."""
import hashlib
import json
import struct
import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.request import HTTPRedirectHandler, ProxyHandler, build_opener

ICONS = {16:'lsjb-tab-16-33e4108b.png',32:'lsjb-tab-32-66a558c3.png',
         180:'lsjb-touch-180-1a3dc3c5.png',192:'lsjb-192-08998c2d.png',512:'lsjb-512-a0ec9dca.png'}

class Links(HTMLParser):
    def __init__(self):
        super().__init__()
        self.items = []
    def handle_starttag(self, tag, attrs):
        if tag == 'link':
            a = dict(attrs)
            self.items.append((a.get('rel'),a.get('sizes'),a.get('href','').removeprefix('./')))

def verify(read, pages):
    for page in pages:
        links = Links()
        links.feed(read(page).decode())
        for n in (16,32,180):
            rel = 'apple-touch-icon' if n == 180 else 'icon'
            assert (rel, f'{n}x{n}', 'img/'+ICONS[n]) in links.items, (page, rel, n)
        assert ('manifest',None,'manifest.json') in links.items
    manifest = json.loads(read('manifest.json'))
    assert manifest['name'] == manifest['short_name'] == 'Family Finance'
    assert {(a['sizes'],a['src']) for a in manifest['icons']} == {
        (f'{n}x{n}', 'img/'+ICONS[n]) for n in (192,512)}
    for n,name in ICONS.items():
        b = read('img/'+name)
        assert b[:8]==b'\x89PNG\r\n\x1a\n' and struct.unpack('>II',b[16:24])==(n,n), name
        assert hashlib.sha256(b).hexdigest()[:8]==name[-12:-4], name
    assert read('touchicon.png') == read('img/'+ICONS[180])

class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self,*args):
        return None

if not __debug__:
    raise RuntimeError('enable assertions')
if sys.argv[1]=='--port':
    client = build_opener(ProxyHandler({}), NoRedirect())
    def fetch(path):
        with client.open('http://127.0.0.1:%d/%s'%(int(sys.argv[2]),path),timeout=8) as r:
            return r.read()
    verify(fetch, ['', 'mobile', 'desktop', 'aa'])
    for name in ['apple-touch-icon.png','apple-touch-icon-precomposed.png','mobile/touchicon.png','desktop/touchicon.png']:
        assert fetch(name)==fetch('touchicon.png')
elif sys.argv[1]=='--archive':
    import io
    import tarfile
    with tarfile.open(sys.argv[2]) as archive:
        layer = json.load(archive.extractfile('manifest.json'))[0]['Layers'][0]
        with tarfile.open(fileobj=io.BytesIO(archive.extractfile(layer).read())) as fs:
            def read(name):
                return fs.extractfile('app/public/'+name).read()
            verify(read, ['index.html','family.html','mobile.html','desktop.html'])
            js = b''.join(fs.extractfile(n).read() for n in fs.getnames() if n.endswith('.js'))
            assert ('/img/'+ICONS[192]).encode() in js
            assert b'ezbookkeeping-192.png' not in js and b'ezbookkeeping-512.png' not in js
else:
    web = Path(sys.argv[1])
    verify(lambda name:(web/name).read_bytes(), ['index.html','family.html','mobile.html','desktop.html'])
    js = b''.join(p.read_bytes() for p in web.rglob('*.js'))
    assert ('/img/'+ICONS[192]).encode() in js
    assert b'ezbookkeeping-192.png' not in js and b'ezbookkeeping-512.png' not in js
print('Family Finance: web, Apple, PWA and tab icons OK')
