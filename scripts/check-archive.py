"""Offline preflight for the single-image archive before docker load."""
import hashlib
import json
import sys
import tarfile

def require(ok, message):
    if not ok:
        raise ValueError(message)

def check(filename, tag):
    with tarfile.open(filename) as archive:
        def read(name):
            return archive.extractfile(name).read()

        def blob(ref):
            data = read('blobs/sha256/' + ref['digest'][7:])
            require(len(data) == ref['size'] and 'sha256:' + hashlib.sha256(data).hexdigest() == ref['digest'], '镜像内容校验失败')
            return data

        layout = json.loads(read('oci-layout'))['imageLayoutVersion']
        require(layout == '1.0.0', '不支持的 OCI 格式版本 ' + layout)
        index, = json.loads(read('index.json'))['manifests']
        manifest = json.loads(blob(index))
        config = json.loads(blob(manifest['config']))
        docker, = json.loads(read('manifest.json'))
        require(index['annotations']['org.opencontainers.image.ref.name'] == tag and docker['RepoTags'] == [tag], '镜像标签不匹配')
        require(config['config']['Labels']['org.opencontainers.image.version'] == tag.rsplit(':',1)[1], '应用版本不匹配')
        require((config['os'], config['architecture']) == ('linux', 'amd64'), '镜像平台不匹配')
        require(json.loads(read(docker['Config'])) == config, '镜像配置不匹配')
        layer, = manifest['layers']
        require(docker['Layers'] == ['blobs/sha256/' + layer['digest'][7:]], '镜像层路径不匹配')
        blob(layer)
        print('OCI', layout, 'linux/amd64', tag, 'OK')

if __name__ == '__main__':
    check(*sys.argv[1:])
