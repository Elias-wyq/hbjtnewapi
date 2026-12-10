#!/usr/bin/env python3
"""Build and replace a local Docker instance, preserving its runtime configuration."""
import argparse
from contextlib import closing
import copy
import datetime
import fcntl
import http.client
import json
import ipaddress
import os
from pathlib import Path
import shutil
import socket
import sqlite3
import subprocess
import sys
import tempfile
import time
from urllib.parse import quote
from urllib.request import ProxyHandler, build_opener

ROOT = Path(__file__).resolve().parent
PROJECT = ROOT.parent
BACKUPS = PROJECT / 'backups'
PRODUCTION_DATA = PROJECT / 'runtime' / 'data'


def backup_sqlite(source_dir, backup_dir):
    databases = sorted(source_dir.glob('*.db'))
    if not databases:
        raise RuntimeError(f'No SQLite databases found in {source_dir}.')
    for database in databases:
        snapshot = backup_dir / database.name
        snapshot.touch(mode=0o600, exist_ok=False)
        with closing(sqlite3.connect(database.resolve().as_uri() + '?mode=ro', uri=True)) as source:
            with closing(sqlite3.connect(snapshot)) as target:
                source.backup(target)
                if target.execute('PRAGMA quick_check').fetchone() != ('ok',):
                    raise RuntimeError(f'SQLite verification failed for {database.name}.')
    return databases


def copy_runtime_data(source_dir, target_dir, backup_dir, databases):
    def copy_owned(source, destination):
        result = shutil.copy2(source, destination)
        if os.geteuid() == 0:
            owner = Path(source).stat()
            os.chown(result, owner.st_uid, owner.st_gid)
        return result

    skipped = {item.name for item in databases}
    skipped.update(item.name + suffix for item in databases for suffix in ('-wal', '-shm', '-journal'))

    def ignore_runtime_files(directory, names):
        if Path(directory) != source_dir:
            return ()
        return [name for name in names if name in skipped or '.db.bak-' in name]

    with tempfile.TemporaryDirectory(prefix='.migrate-', dir=target_dir.parent) as staging:
        staged_data = Path(staging) / 'data'
        shutil.copytree(source_dir, staged_data, symlinks=True, copy_function=copy_owned,
                        ignore=ignore_runtime_files)
        for database in databases:
            target = staged_data / database.name
            shutil.copy2(backup_dir / database.name, target)
            os.chmod(target, database.stat().st_mode & 0o777)
            if os.geteuid() == 0:
                owner = database.stat()
                os.chown(target, owner.st_uid, owner.st_gid)
        if os.geteuid() == 0:
            for directory in (staged_data, *(path for path in staged_data.rglob('*')
                                             if path.is_dir() and not path.is_symlink())):
                owner = (source_dir / directory.relative_to(staged_data)).stat()
                os.chown(directory, owner.st_uid, owner.st_gid)
        if target_dir.exists() or target_dir.is_symlink():
            raise RuntimeError(f'Destination already exists: {target_dir}')
        staged_data.rename(target_dir)


def replace_data_bind(config, mounts, source, target):
    host = config['HostConfig']
    source = str(source)
    target = str(target)
    for mount in mounts:
        path = mount.get('Destination', '')
        mount_source = mount.get('Source', '')
        if path == '/data':
            if mount.get('Type') != 'bind' or not mount.get('RW'):
                raise RuntimeError('The existing /data mount must be a writable bind.')
        elif path.startswith('/data/') or mount_source.startswith(source + '/'):
            raise RuntimeError('A separate mount overlaps the data directory. Review it before switching.')
    updated = 0
    for index, bind in enumerate(host.get('Binds') or []):
        paths = bind.split(':', 2)
        if paths[:2] == [source, '/data']:
            host['Binds'][index] = ':'.join([target, *paths[1:]])
            updated += 1
    for mount in host.get('Mounts') or []:
        if mount.get('Source') == source and mount.get('Target') == '/data':
            mount['Source'] = target
            updated += 1
    if updated != 1:
        raise RuntimeError('Could not uniquely replace the existing /data bind.')


class DockerConnection(http.client.HTTPConnection):
    def __init__(self, socket_path):
        super().__init__('localhost', timeout=120)
        self.socket_path = socket_path

    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        self.sock.settimeout(self.timeout)
        self.sock.connect(self.socket_path)


class Docker:
    def __init__(self):
        host = os.environ.get('DOCKER_HOST', 'unix:///var/run/docker.sock')
        if not host.startswith('unix://'):
            raise RuntimeError('This script supports a local unix:// Docker daemon only.')
        self.socket_path = host.removeprefix('unix://')
        self.prefix = ''
        version = self.request('GET', '/version')
        self.prefix = '/v' + version['ApiVersion']

    def request(self, method, path, data=None):
        connection = DockerConnection(self.socket_path)
        body = None if data is None else json.dumps(data).encode()
        try:
            connection.request(method, self.prefix + path, body,
                               {'Content-Type': 'application/json'})
            response = connection.getresponse()
            raw = response.read()
            if response.status >= 400:
                # Do not print daemon responses which could contain runtime configuration.
                raise RuntimeError(f'Docker API {method} {path.split("?")[0]} returned HTTP {response.status}.')
            return json.loads(raw) if raw else None
        finally:
            connection.close()


def replacement_config(old, image, bind_address=None, internal_port=3000, host_port=3000):
    if not 1 <= host_port <= 65535:
        raise ValueError('Host port must be between 1 and 65535.')
    host = copy.deepcopy(old['HostConfig'])
    if host.get('AutoRemove'):
        raise RuntimeError('Automatic-removal containers require a separate rollback plan.')
    if host.get('NetworkMode', '').startswith(('container:', 'service:')):
        raise RuntimeError('Shared container networking requires a separate deployment plan.')
    if host.get('ContainerIDFile') or host.get('Links'):
        raise RuntimeError('Legacy links or ContainerIDFile require a separate deployment plan.')
    config = copy.deepcopy(old['Config'])
    config['Image'] = image
    endpoints = {}
    for name, endpoint in old.get('NetworkSettings', {}).get('Networks', {}).items():
        ipam = endpoint.get('IPAMConfig') or {}
        if ipam.get('IPv4Address') or ipam.get('IPv6Address'):
            raise RuntimeError('Static container IPs require a separate rollback plan.')
        endpoints[name] = {
            'Aliases': [alias for alias in endpoint.get('Aliases') or []
                        if alias not in (old['Id'], old['Id'][:12])]
        }
    # Reuse anonymous volumes as well as explicit bind/named-volume mounts.
    explicit = {item.split(':')[1] for item in host.get('Binds') or []}
    explicit.update(item['Target'] for item in host.get('Mounts') or [])
    for mount in old.get('Mounts', []):
        if mount['Type'] in ('bind', 'volume') and mount['Destination'] not in explicit:
            source = mount.get('Name') or mount['Source']
            mode = 'rw' if mount.get('RW', True) else 'ro'
            host.setdefault('Binds', [])
            host['Binds'] = (host['Binds'] or []) + [f"{source}:{mount['Destination']}:{mode}"]
    if bind_address:
        address = str(ipaddress.IPv4Address(bind_address))
        if host.get('NetworkMode') in ('host', 'none'):
            raise RuntimeError('This container does not use port-mapped networking; no changes made.')
        port_key = f'{internal_port}/tcp'
        bindings = host.get('PortBindings') or {}
        bindings[port_key] = [{'HostIp': address, 'HostPort': str(host_port)}]
        host['PortBindings'] = bindings
        config['ExposedPorts'] = config.get('ExposedPorts') or {}
        config['ExposedPorts'][port_key] = {}
    config['HostConfig'] = host
    config['NetworkingConfig'] = {'EndpointsConfig': endpoints}
    return config



def diagnose_network(proxy):
    """Test one small public module with the existing Go image; never touch the service."""
    with tempfile.TemporaryDirectory() as temp:
        source = Path(temp) / 'source'
        subprocess.run([str(PROJECT / 'hbjt' / 'build.sh'), '--prepare', str(source)], check=True)
        dockerfile = (source / 'Dockerfile').read_text()
    go_image = next(line.split()[1] for line in dockerfile.splitlines()
                    if line.startswith('FROM golang:'))
    inspected = subprocess.run(['docker', 'image', 'inspect', go_image],
                               capture_output=True)
    if inspected.returncode:
        raise RuntimeError('The Go build image is not cached locally; diagnostic did not pull anything.')
    module = 'github.com/go-audio/aiff@v1.1.0'
    print(f'Network diagnostic: {proxy}; module: {module}', flush=True)
    print('Four isolated download checks. The running application and its data are untouched.', flush=True)
    outcomes = []
    for network, http1 in [('bridge', False), ('bridge', True), ('host', False), ('host', True)]:
        label = f"network={network}, HTTP/2={'disabled' if http1 else 'default'}"
        print(f'Checking {label} ...', flush=True)
        command = ['docker', 'run', '--rm', '--network', network,
                   '--env', 'GOPROXY=' + proxy, '--env', 'GOSUMDB=sum.golang.org',
                   '--env', 'GODEBUG=' + ('http2client=0' if http1 else ''),
                   '--entrypoint', 'go', go_image, 'mod', 'download', '-json', module]
        # Named diagnostic containers allow cleanup even when the client times out.
        probe_name = 'hbjt-network-probe-' + str(os.getpid()) + '-' + str(time.time_ns())
        command[3:3] = ['--name', probe_name]
        try:
            result = subprocess.run(command, capture_output=True, text=True, timeout=40)
            success = result.returncode == 0
            message = ''
            if not success:
                try:
                    message = json.loads(result.stdout).get('Error', '')
                except ValueError:
                    pass
                if not message:
                    message = (result.stderr or result.stdout).strip()
            print(('PASS ' if success else 'FAIL ') + label, flush=True)
            if message:
                print(message[-1200:], flush=True)
            outcomes.append((network, http1, success))
        except subprocess.TimeoutExpired:
            print('FAIL ' + label + ': timed out after 40 seconds', flush=True)
            outcomes.append((network, http1, False))
        finally:
            subprocess.run(['docker', 'rm', '--force', probe_name],
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    if not any(ok for _, _, ok in outcomes):
        print('All probes failed. Do not repeat the full build; send these diagnostics for network/proxy analysis.')
        return
    network, http1, _ = next(item for item in outcomes if item[2])
    flags = ['--go-proxy', proxy]
    if network == 'host':
        flags += ['--build-network', 'host']
    if http1:
        flags += ['--go-http1']
    # Print JSON instead of a shell command: no untrusted values are interpolated into shell syntax.
    print('Successful small-module probe. Suggested deployment arguments: ' + json.dumps(flags))
    print('This verifies only the test module, not every project dependency.')




def verify_image(image):
    """Execute the image's binary before stopping the production container."""
    name = 'hbjt-image-check-' + str(time.time_ns())
    print('Checking image executable in isolated version mode; production data is not mounted.', flush=True)
    try:
        result = subprocess.run(
            ['docker', 'run', '--rm', '--name', name, '--network', 'none',
             '--entrypoint', '/new-api', image, '--version'],
            capture_output=True, timeout=30)
        if result.returncode:
            output = (result.stdout or b'') + (result.stderr or b'')
            print(output.decode(errors='replace')[-3000:], flush=True)
            raise RuntimeError('Image executable verification failed. Original service was not stopped; check CPU architecture and runtime libraries.')
    except subprocess.TimeoutExpired as error:
        raise RuntimeError('Image executable verification timed out. Original service was not stopped.') from error
    finally:
        subprocess.run(['docker', 'rm', '--force', name],
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    print('Image executable verification passed.', flush=True)


def verify_published_service(address, host_port=3000):
    # Check the selected server interface directly, ignoring shell proxy settings.
    host = '127.0.0.1' if str(address) == '0.0.0.0' else str(address)
    url = f'http://{host}:{host_port}/api/status'
    with build_opener(ProxyHandler({})).open(url, timeout=10) as response:
        if not json.load(response).get('success') is True:
            raise RuntimeError('The published endpoint did not return a successful API status.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--container', help='Existing running container; default: detect by original data mount')
    parser.add_argument('--data-dir', type=Path, default=PRODUCTION_DATA,
                        help='Production bind directory or migration destination')
    parser.add_argument('--move-from', type=Path,
                        help='Migrate the current SQLite bind from this directory, using the current image by default')
    parser.add_argument('--backup-only', action='store_true',
                        help='Take a verified online SQLite snapshot without contacting Docker')
    parser.add_argument('--database-backed-up', action='store_true', help='External database was backed up separately')
    parser.add_argument('--check', action='store_true', help='Read-only preflight without build or replacement')
    parser.add_argument('--go-proxy', help='Override the Docker build GOPROXY (default: Dockerfile mirror configuration)')
    parser.add_argument('--diagnose-network', action='store_true', help='Run isolated download probes without building or changing the running application')
    parser.add_argument('--build-network', choices=['default', 'host'], help='Select Docker build networking (Linux)')
    parser.add_argument('--go-http1', action='store_true', help='Disable HTTP/2 only in the Go build stage')
    parser.add_argument('--bind-address', type=ipaddress.IPv4Address, help='Publish the HTTP service on this server IPv4 address')
    parser.add_argument('--host-port', type=int, default=3000, help='Published server HTTP port, default: 3000; use with --bind-address')
    parser.add_argument('--rebind-only', action='store_true', help='Reuse the exact running image and only change port bindings; do not build')
    parser.add_argument('--verify-image', metavar='IMAGE', help='Only check whether an existing image executable starts; do not deploy')
    parser.add_argument('--image', help='Deploy an already-built local image without rebuilding it')
    args = parser.parse_args()
    args.data_dir = args.data_dir.resolve()
    source_dir = args.move_from.resolve() if args.move_from else args.data_dir
    stamp = datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%S.%fZ')
    backup_dir = BACKUPS / stamp
    if args.backup_only:
        if args.check or args.image or args.rebind_only or args.verify_image or args.diagnose_network:
            parser.error('--backup-only cannot be combined with other operation modes')
        backup_dir.mkdir(parents=True, mode=0o700)
        backup_sqlite(source_dir, backup_dir)
        print(f'Verified SQLite snapshot: {backup_dir}')
        return
    if args.move_from:
        if args.rebind_only or args.bind_address:
            parser.error('Data migration preserves the existing port bindings')
        if args.data_dir.exists() or args.data_dir.is_symlink():
            parser.error(f'The migration destination already exists: {args.data_dir}')
        if source_dir in args.data_dir.parents or args.data_dir in source_dir.parents:
            parser.error('Source and destination must use separate directories')
        if not (source_dir / 'one-api.db').is_file():
            parser.error(f'Expected one-api.db in {source_dir}')
    if not 1 <= args.host_port <= 65535:
        parser.error('--host-port must be between 1 and 65535')
    if args.host_port != 3000 and not args.bind_address:
        parser.error('--host-port requires --bind-address')
    if args.rebind_only and args.image:
        parser.error('--rebind-only cannot be combined with --image')
    if args.rebind_only and not args.bind_address:
        parser.error('--rebind-only requires --bind-address')
    if not (args.check or args.verify_image or args.diagnose_network):
        deployment_lock = (ROOT / '.deployment.lock').open('a')
        try:
            fcntl.flock(deployment_lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError as error:
            raise RuntimeError('Another deployment is already in progress.') from error
        if args.move_from and args.data_dir.exists():
            raise RuntimeError(f'Destination already exists: {args.data_dir}')
    docker = Docker()
    if args.verify_image:
        verify_image(args.verify_image)
        return
    if args.diagnose_network:
        diagnose_network(args.go_proxy or 'https://goproxy.cn')
        return
    if args.container:
        old = docker.request('GET', '/containers/' + quote(args.container, safe='') + '/json')
    else:
        matches = []
        for item in docker.request('GET', '/containers/json?all=1'):
            if any(m.get('Source') == str(source_dir) and m.get('Destination') == '/data'
                   for m in item.get('Mounts', [])):
                matches.append(item['Id'])
        if len(matches) != 1:
            raise RuntimeError('Could not uniquely detect the existing container. Use --container NAME.')
        old = docker.request('GET', '/containers/' + matches[0] + '/json')
    if not old['State']['Running']:
        raise RuntimeError('The selected original container is not running; no changes made.')
    mounts = old.get('Mounts', [])
    if not any(m.get('Source') == str(source_dir) and m.get('Destination') == '/data' for m in mounts):
        raise RuntimeError('Expected original data directory is not mounted at /data; no changes made.')
    env = dict(value.split('=', 1) for value in old['Config'].get('Env', []) if '=' in value)
    if args.move_from:
        if env.get('SQL_DSN') or env.get('LOG_SQL_DSN'):
            raise RuntimeError('This migration requires the primary and log databases to use the local SQLite bind.')
        if env.get('SQLITE_PATH') not in (None, '', 'one-api.db', './one-api.db', '/data/one-api.db'):
            raise RuntimeError('Review the custom SQLITE_PATH before migrating the bind.')
    if env.get('SQL_DSN') and not args.database_backed_up and not args.rebind_only:
        raise RuntimeError('Back up the configured external database first, then use --database-backed-up.')
    if env.get('LOG_SQL_DSN') and not args.database_backed_up and not args.rebind_only:
        raise RuntimeError('Back up the external log database first, then use --database-backed-up.')
    ports = list(old.get('NetworkSettings', {}).get('Ports') or {})
    if '3000/tcp' in ports:
        internal_port = 3000
    elif len(ports) == 1 and ports[0].endswith('/tcp'):
        internal_port = int(ports[0].split('/')[0])
    else:
        raise RuntimeError('Could not determine the HTTP port; no changes made.')
    if args.bind_address:
        try:
            with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as probe:
                probe.bind((str(args.bind_address), 0))
        except OSError as error:
            raise RuntimeError(f'Cannot bind server address {args.bind_address}: errno={error.errno}, {error.strerror}. No changes made.') from error
        print(f'Requested HTTP bind: {args.bind_address}:{args.host_port}', flush=True)
        if str(args.bind_address) == '0.0.0.0':
            print('Binding all host IPv4 interfaces. Use the server access IP in your browser, not 0.0.0.0.', flush=True)
        current = (old['HostConfig'].get('PortBindings') or {}).get(f'{internal_port}/tcp') or []
        already_published = any(
            item.get('HostPort') == str(args.host_port) and item.get('HostIp', '') in ('', '0.0.0.0', str(args.bind_address))
            for item in current
        )
        if args.rebind_only and already_published:
            if args.check:
                print('Port is already published on the requested interface. No changes made.')
                return
            try:
                verify_published_service(args.bind_address, args.host_port)
            except (OSError, ValueError, RuntimeError) as error:
                raise RuntimeError('Docker already publishes this address, but its API check failed. Check service listening and firewall/routing; the container was not changed.') from error
            print(f'Existing HTTP binding {args.bind_address}:{args.host_port} passed the server-local API check; no container restart needed.')
            print('Access from another computer still depends on its network route and server firewall rules.')
            return
    if args.bind_address:
        existing_bindings = old['HostConfig'].get('PortBindings') or {}
        old_uses_target = any(item.get('HostPort') == str(args.host_port)
                              for items in existing_bindings.values() for item in items or [])
        if not old_uses_target:
            try:
                with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as probe:
                    probe.bind((str(args.bind_address), args.host_port))
            except OSError as error:
                raise RuntimeError(f'Cannot use {args.bind_address}:{args.host_port}: errno={error.errno}, {error.strerror}. Original service was not changed.') from error
    image = args.image or ('new-api-hbjt:' + stamp.lower())
    if args.rebind_only:
        image = old['Image']
    if args.move_from and not args.image:
        image = old['Image']
    payload = replacement_config(old, image, args.bind_address, internal_port, args.host_port)
    if args.move_from:
        replace_data_bind(payload, mounts, source_dir, args.data_dir)
    name = old['Name'].lstrip('/')
    backup_name = name + ('-before-rebind-' if args.rebind_only else '-before-hbjt-') + stamp.lower()
    print(f'Original container: {name}; data: {source_dir}; internal port: {internal_port}', flush=True)
    if args.move_from:
        print(f'New bind: {args.data_dir} -> /data', flush=True)
    if args.check:
        print('Preflight passed. No changes made.')
        return
    if args.rebind_only or (args.move_from and not args.image):
        print('Reusing the exact running image.', flush=True)
    elif args.image:
        print('Using existing image ' + image + '; skipping the build.', flush=True)
        subprocess.run(['docker', 'image', 'inspect', image], check=True, stdout=subprocess.DEVNULL)
    else:
        print('Building the branded frontend and backend; the original service stays running during the build.', flush=True)
        build_command = [str(PROJECT / 'hbjt' / 'build.sh'), image]
        if args.build_network:
            build_command.extend(['--network', args.build_network])
        if args.go_http1:
            build_command.extend(['--build-arg', 'GO_DOWNLOAD_GODEBUG=http2client=0'])
        if args.go_proxy:
            build_command.extend(['--build-arg', 'GOPROXY=' + args.go_proxy])
        subprocess.run(build_command, check=True)
        subprocess.run(['docker', 'image', 'inspect', image], check=True, stdout=subprocess.DEVNULL)
    if not args.rebind_only and (not args.move_from or args.image):
        verify_image(image)
    if args.move_from:
        args.data_dir.parent.mkdir(parents=True, mode=0o700, exist_ok=True)
    backup_dir.mkdir(parents=True, mode=0o700)
    backup_dir.chmod(0o700)
    stopped = False
    renamed = False
    new_id = None
    try:
        docker.request('POST', f"/containers/{old['Id']}/stop?t=60")
        stopped = True
        if not env.get('SQL_DSN'):
            databases = backup_sqlite(source_dir, backup_dir)
            if args.move_from:
                copy_runtime_data(source_dir, args.data_dir, backup_dir, databases)
        docker.request('POST', f"/containers/{old['Id']}/rename?name={quote(backup_name)}")
        renamed = True
        new_id = docker.request('POST', '/containers/create?name=' + quote(name), payload)['Id']
        if args.move_from:
            candidate = docker.request('GET', f'/containers/{new_id}/json')
            if not any(mount.get('Source') == str(args.data_dir)
                       and mount.get('Destination') == '/data' and mount.get('RW')
                       for mount in candidate.get('Mounts', [])):
                raise RuntimeError('Docker did not attach the migrated directory to /data.')
        docker.request('POST', f'/containers/{new_id}/start')
        deadline = time.monotonic() + 120
        last_check = 'no successful API response'
        while time.monotonic() < deadline:
            try:
                result = subprocess.run(
                    ['docker', 'exec', new_id, 'wget', '--no-proxy', '-q', '-T', '5', '-O', '-',
                     f'http://127.0.0.1:{internal_port}/api/status'],
                    capture_output=True, timeout=10)
                last_check = f'API probe exit code {result.returncode}'
                if result.returncode == 0 and json.loads(result.stdout).get('success') is True:
                    last_check = 'API passed; checking homepage branding'
                    page = subprocess.run(
                        ['docker', 'exec', new_id, 'wget', '--no-proxy', '-q', '-T', '5', '-O', '-',
                         f'http://127.0.0.1:{internal_port}/'],
                        capture_output=True, timeout=10, check=True)
                    if args.rebind_only or (args.move_from and not args.image) or '湖北交投'.encode() in page.stdout:
                        if args.bind_address:
                            verify_published_service(args.bind_address, args.host_port)
                        break
            except (subprocess.SubprocessError, ValueError, OSError, RuntimeError) as error:
                last_check = 'Verification error: ' + type(error).__name__
            time.sleep(2)
        else:
            raise RuntimeError('Service verification timed out. Last check: ' + last_check)
    except BaseException:
        if new_id:
            try:
                candidate = docker.request('GET', f'/containers/{new_id}/json')
                state = candidate.get('State', {})
                summary = {key: state.get(key) for key in ('Status', 'Running', 'Restarting', 'ExitCode', 'OOMKilled', 'Error')}
                diagnostic = backup_dir / 'failed-container-state.json'
                diagnostic.write_text(json.dumps(summary, indent=2) + '\n')
                diagnostic.chmod(0o600)
                logs = subprocess.run(['docker', 'logs', '--tail', '120', new_id], capture_output=True, timeout=15)
                log_path = backup_dir / 'failed-container.log'
                log_path.write_bytes((logs.stdout or b'') + (logs.stderr or b''))
                log_path.chmod(0o600)
                print(f'Failed-container diagnostics saved privately under {backup_dir}', file=sys.stderr)
            except Exception:
                print('Could not save all failure diagnostics; continuing container rollback.', file=sys.stderr)
        try:
            if new_id:
                docker.request('DELETE', f'/containers/{new_id}?force=1')
            if renamed:
                docker.request('POST', f"/containers/{old['Id']}/rename?name={quote(name)}")
            if stopped:
                docker.request('POST', f"/containers/{old['Id']}/start")
            print('Original container restarted. Database snapshots were kept; databases were not overwritten.', file=sys.stderr)
            if args.move_from and args.data_dir.exists():
                print(f'Retained migrated data at {args.data_dir}. Review writes received by the candidate before retrying.',
                      file=sys.stderr)
        except Exception:
            print('Automatic container rollback failed. Restore the retained original container manually.', file=sys.stderr)
        raise
    print(f'Deployment verified. Retained original container: {backup_name}')
    print(f'Database backup directory: {backup_dir}')
    if args.bind_address:
        print(f'HTTP binding {args.bind_address}:{args.host_port} passed the server-local API check.')
        print('Verify access from another computer; network routing and firewall rules may still restrict remote access.')
    for key, bindings in (payload['HostConfig'].get('PortBindings') or {}).items():
        for binding in bindings or []:
            if key.endswith('/tcp'):
                print(f"HTTP binding: {binding.get('HostIp', '')}:{binding['HostPort']} -> {key}")
    labels = old['Config'].get('Labels') or {}
    service = labels.get('com.docker.compose.service')
    if service:
        override = ROOT / 'docker-compose.hbjt-image.json'
        service_override = {'image': image, 'volumes': [
            {'type': 'bind', 'source': str(args.data_dir), 'target': '/data'},
        ]}
        override.write_text(json.dumps({'services': {service: service_override}}, indent=2) + '\n')
        print(f'Compose-managed service: include {override} in future compose commands to retain this image.')
        if args.bind_address:
            print(f'Also update the original compose service ports to {args.bind_address}:{args.host_port}:{internal_port} before future compose recreations.')


if __name__ == '__main__':
    try:
        main()
    except (Exception, KeyboardInterrupt) as error:
        # Avoid exception strings from subprocesses or daemon responses containing configuration.
        if isinstance(error, RuntimeError):
            print(str(error), file=sys.stderr)
        else:
            print(f'Deployment stopped ({type(error).__name__}). Check Docker access and build output.', file=sys.stderr)
        sys.exit(1)
