"""Make an offline Linux/amd64 scratch image from the two release builds."""
from pathlib import Path
import hashlib, json, gzip, io, tarfile, sys

base = Path(__file__).resolve().parents[2]
program, web, output, ca = map(Path, sys.argv[1:])
import subprocess
subprocess.run([sys.executable, str(base/'scripts/check-brand.py'), str(web)], check=True)
version = "1.3"
tag = "lsjbstory/family-finance:" + version
files = {'etc/ssl/certs/ca-certificates.crt':ca,'app/finance': program, 'app/finance.ini': base / 'release/finance/finance.ini', 'app/LICENSE': base / 'LICENSE'}
for folder, name in ((web, 'public'), (base/'templates', 'templates')):
    for f in sorted(folder.rglob('*')):
        if f.is_file() and not f.name.startswith('.'):
            assert not f.is_symlink() and f.suffix not in ('.map','.db','.key','.ini','.sql','.env')
            files['app/'+name+'/'+f.relative_to(folder).as_posix()] = f
assert program.read_bytes()[:4] == b'\x7fELF' and program.read_bytes()[18:20] == b'\x3e\x00'
for page in ('index','desktop','mobile','family'):
    html = (web/(page+'.html')).read_text()
    assert '<title>Family Finance</title>' in html
    for icon in ('lsjb-tab-16-33e4108b.png', 'lsjb-tab-32-66a558c3.png'):
        assert '/img/'+icon in html and (web/'img'/icon).is_file()

def add(tar, name, data, mode=0o644):
    info = tarfile.TarInfo(name)
    info.mode, info.size = mode, len(data)
    tar.addfile(info, io.BytesIO(data))

def digest(data):
    return 'sha256:'+hashlib.sha256(data).hexdigest()

def packed(obj):
    return json.dumps(obj,separators=(',',':')).encode()

def path(ref):
    return 'blobs/sha256/'+ref['digest'][7:]

layer = io.BytesIO()
with tarfile.open(fileobj=layer,mode='w') as tar:
    for name,f in files.items():
        add(tar,name,f.read_bytes(),0o755 if name=='app/finance' else 0o644)
with tarfile.open(output,'w:gz',compresslevel=1) as tar:
    def blob(kind,data):
        ref={'mediaType':'application/vnd.oci.image.'+kind,'size':len(data),'digest':digest(data)}
        add(tar,path(ref),data)
        return ref
    layerRef=blob('layer.v1.tar+gzip',gzip.compress(layer.getvalue(),mtime=0))
    config=blob('config.v1+json',packed({
        'architecture':'amd64','os':'linux',
        'config':{'WorkingDir':'/app','Entrypoint':['/app/finance','server','run','--conf-path=/app/finance.ini'],
                  'ExposedPorts':{'8080/tcp':{}},'Labels':{'org.opencontainers.image.title':'Family Finance','org.opencontainers.image.version':version}},
        'rootfs':{'type':'layers','diff_ids':[digest(layer.getvalue())]},
        'history':[{'created_by':'Family Finance release ' + version}]}))
    manifest=blob('manifest.v1+json',packed({'schemaVersion':2,'mediaType':'application/vnd.oci.image.manifest.v1+json','config':config,'layers':[layerRef]}))
    manifest.update(platform={'os':'linux','architecture':'amd64'},annotations={'io.containerd.image.name':'docker.io/'+tag,'org.opencontainers.image.ref.name':tag})
    add(tar,'index.json',packed({'schemaVersion':2,'mediaType':'application/vnd.oci.image.index.v1+json','manifests':[manifest]}))
    # OCI layout is a file format, independent of the application release.
    add(tar,'oci-layout',packed({'imageLayoutVersion':'1.0.0'}))
    add(tar,'manifest.json',packed([{'Config':path(config),'RepoTags':[tag],'Layers':[path(layerRef)]}]))
print(len(files),'files',manifest['digest'])
