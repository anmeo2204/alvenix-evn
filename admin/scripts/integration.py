#!/usr/bin/env python3
"""Final-QA only: isolated Admin/Go/Postgres/Chromium acceptance, no API mocks."""
import ipaddress
import json
import os
from pathlib import Path
import pty
import re
import secrets
import select
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import time
import urllib.parse
import urllib.request

ADMIN = Path(__file__).resolve().parents[1]
BACKEND = ADMIN.parent / 'backend'


class Blocked(Exception):
    pass


def require(condition, message):
    if not condition:
        raise Blocked(message)


def run(args, env, label, cwd=ADMIN, input=None):
    result = subprocess.run(args, cwd=cwd, env=env, input=input,
                            text=True, capture_output=True, timeout=180)
    require(result.returncode == 0, label + ' failed (output hidden)')
    return result.stdout.strip()


def create_user(binary, env, email, password):
    master, slave = pty.openpty()
    process = None
    try:
        process = subprocess.Popen([str(binary), '-email', email], env=env,
                                   stdin=slave, stdout=slave, stderr=slave)
        os.close(slave)
        slave = None
        output = b''
        deadline = time.monotonic() + 30
        for prompt in (b'Password: ', b'Confirm password: '):
            while prompt not in output:
                require(time.monotonic() < deadline and process.poll() is None,
                        'create-user prompt unavailable')
                readable, _, _ = select.select([master], [], [], 0.1)
                if readable:
                    output += os.read(master, 4096)
            os.write(master, (password + '\n').encode())
            output = b''
        require(process.wait(timeout=30) == 0, 'create-user failed')
    finally:
        if process is not None and process.poll() is None:
            process.kill()
            process.wait()
        os.close(master)
        if slave is not None:
            os.close(slave)


def port(name, default):
    value = os.environ.get(name, default)
    require(re.fullmatch(r'[0-9]+', value) and 1024 <= int(value) <= 65535,
            name + ' must be a numeric unprivileged loopback port')
    return int(value)


def owned_listener(pid, port_number, env):
    output = run(['lsof', '-nP', '-a', '-p', str(pid), '-iTCP:' + str(port_number),
                  '-sTCP:LISTEN', '-Fn'], env, 'Owned listener check')
    require('n127.0.0.1:' + str(port_number) in output,
            'Expected owned loopback listener missing')


def main():
    processes = []
    schema_created = False
    schema = 'admin_acceptance_' + secrets.token_hex(12)
    cleanup_ok = True
    unconfirmed_processes = []
    result_code = 2
    env = {}
    sql = None
    def stop_signal(_number, _frame):
        raise Blocked('Interrupted; cleaning owned resources')
    signal.signal(signal.SIGTERM, stop_signal)
    signal.signal(signal.SIGINT, stop_signal)
    try:
        connection = os.environ.get('IDENTITY_TEST_DATABASE_URL', '')
        url = urllib.parse.urlsplit(connection)
        require(url.scheme in ('postgres', 'postgresql') and url.path == '/golang_core_test'
                and not url.fragment and url.hostname is not None,
                'IDENTITY_TEST_DATABASE_URL must name operator-provisioned golang_core_test')
        address = ipaddress.ip_address(url.hostname)
        require(address.is_loopback, 'Database must use one numeric loopback address')
        approved = os.environ.get('ADMIN_INTEGRATION_DB_USER', '')
        user = urllib.parse.unquote(url.username or '')
        require(approved and user == approved, 'URL user must equal explicit ADMIN_INTEGRATION_DB_USER')
        query = urllib.parse.parse_qsl(url.query, keep_blank_values=True, strict_parsing=True)
        require(len(dict(query)) == len(query) and all(k in ('sslmode', 'connect_timeout') for k, _ in query),
                'URL overrides, options, services and fallback targets are forbidden')
        options = dict(query)
        require(options.get('sslmode', 'disable') in ('disable', 'require', 'verify-ca', 'verify-full'),
                'Unsafe SSL fallback mode')
        require(re.fullmatch(r'[1-9][0-9]*', options.get('connect_timeout', '3')) is not None,
                'Invalid connect_timeout')
        db_port = url.port or 5432
        api_port = port('ADMIN_INTEGRATION_API_PORT', '4181')
        web_port = port('ADMIN_INTEGRATION_WEB_PORT', '4180')
        require(api_port != web_port and api_port != db_port and web_port != db_port,
                'Database/API/web ports must differ')
        for tool in ('go', 'goose', 'psql', 'node', 'lsof'):
            require(shutil.which(tool), 'Required tool missing: ' + tool)
        require((ADMIN / 'node_modules').is_dir(), 'Existing admin/node_modules required')
        env = {k: v for k, v in os.environ.items()
               if k in ('PATH', 'HOME', 'TMPDIR', 'LANG', 'LC_ALL', 'CI', 'SystemRoot')}
        env.update(GOENV='off', GOTOOLCHAIN='local', PGHOST=str(address), PGPORT=str(db_port),
                   PGDATABASE='golang_core_test', PGUSER=user, PGCONNECT_TIMEOUT='3',
                   PGSSLMODE=options.get('sslmode', 'disable'), PGSERVICEFILE=os.devnull,
                   PGPASSFILE=os.devnull)
        password = urllib.parse.unquote(url.password) if url.password is not None else os.environ.get('PGPASSWORD', '')
        if password:
            env['PGPASSWORD'] = password
        chromium = run(['node', '--input-type=module', '-e',
             "import {chromium} from '@playwright/test'; import {accessSync,constants} from 'node:fs'; const p=chromium.executablePath(); accessSync(p,constants.X_OK); console.log(p)"], env, 'Chromium prerequisite')
        run([chromium, '--version'], env, 'Chromium runtime prerequisite')
        run(['go', 'version'], env, 'Go prerequisite', BACKEND)
        run(['goose', '-version'], env, 'Goose prerequisite')
        for number in (api_port, web_port):
            with socket.socket() as listener:
                listener.bind(('127.0.0.1', number))
        def execute(statement):
            return run(['psql', '-X', '-w', '-qAt', '-v', 'ON_ERROR_STOP=1'], env, 'SQL', input=statement)
        sql = execute
        actual = json.loads(sql("SELECT json_build_object('database',current_database(),'user',current_user,"
            "'session_user',session_user,'server',inet_server_addr(),'client',inet_client_addr(),"
            "'port',inet_server_port(),'recovery',pg_is_in_recovery(),"
            "'readonly',current_setting('transaction_read_only'),'create',"
            "has_database_privilege(current_user,current_database(),'CREATE'))"))
        require(actual['database'] == 'golang_core_test' and actual['user'] == user
                and actual['session_user'] == user and actual['port'] == db_port
                and ipaddress.ip_address(actual['server']) == address
                and ipaddress.ip_address(actual['client']) == address
                and not actual['recovery'] and actual['readonly'] == 'off' and actual['create'],
                'Actual database identity/address/write/CREATE checks disagree')
        # All prerequisites above are read-only. Only generated identifiers enter SQL below.
        # A failed SQL invocation may still have created the schema before losing its response.
        schema_created = True
        sql('CREATE SCHEMA ' + schema)
        env['PGOPTIONS'] = '-csearch_path=' + schema
        def verify_schema():
            require(sql("SELECT current_schema() || ':' || current_setting('search_path') || ':' || "
                        "(SELECT pg_get_userbyid(nspowner) FROM pg_namespace WHERE nspname=current_schema())")
                    == schema + ':' + schema + ':' + user, 'Owned schema/search_path mismatch')
        verify_schema()
        host = '[' + str(address) + ']' if address.version == 6 else str(address)
        credentials = urllib.parse.quote(user, safe='')
        if password:
            credentials += ':' + urllib.parse.quote(password, safe='')
        controlled_url = urllib.parse.urlunsplit(('postgresql', credentials + '@' + host + ':' + str(db_port),
            '/golang_core_test', urllib.parse.urlencode([('sslmode', env['PGSSLMODE']),
            ('connect_timeout', '3'), ('search_path', schema)]), ''))
        origin = 'http://127.0.0.1:' + str(web_port)
        env.update(DATABASE_URL=controlled_url, GOOSE_DBSTRING=controlled_url, GOOSE_DRIVER='postgres',
                   GOOSE_MIGRATION_DIR=str(BACKEND / 'migrations'), APP_ENV='test',
                   HTTP_ADDR='127.0.0.1:' + str(api_port), APP_ORIGIN=origin, LOG_LEVEL='error',
                   SESSION_TTL='24h', SESSION_COOKIE_SECURE='false',
                   API_PROXY_TARGET='http://127.0.0.1:' + str(api_port), ADMIN_REAL_INTEGRATION='1',
                   ADMIN_INTEGRATION_SCHEMA=schema, ADMIN_INTEGRATION_DB_USER=user,
                   ADMIN_INTEGRATION_WEB_PORT=str(web_port))
        run(['goose', '-env=none', 'up'], env, 'Migration Up', BACKEND)
        verify_schema()
        expected = [str(int(p.name.split('_')[0])) for p in sorted((BACKEND / 'migrations').glob('*.sql'))]
        require(sql('SELECT version_id FROM goose_db_version WHERE version_id>0 AND is_applied ORDER BY version_id').splitlines() == expected,
                'Migration versions mismatch')
        require(sql("SELECT count(*) FROM pg_tables WHERE schemaname=current_schema() AND tablename IN "
                    "('users','sessions','roles','permissions','user_roles','role_permissions','categories')") == '7',
                'Required migrated tables missing')
        with tempfile.TemporaryDirectory(prefix='admin-acceptance-') as temp:
            binaries = Path(temp)
            for name in ('api', 'create-user', 'rbac-bootstrap'):
                run(['go', 'build', '-o', str(binaries / name), './cmd/' + name], env, 'Build ' + name, BACKEND)
            # Sync only the verified run schema, before starting any API/writer.
            run([str(binaries / 'rbac-bootstrap')], env, 'Run RBAC bootstrap', BACKEND)
            email = schema + '@example.test'
            secret = secrets.token_urlsafe(24)
            create_user(binaries / 'create-user', env, email, secret)
            require(sql("SELECT count(*) FROM users WHERE email='" + email + "'") == '1', 'Run account readback failed')
            # Keep the original category actor/custom role initially without any grants.
            sql("INSERT INTO roles(name) VALUES ('acceptance'); INSERT INTO permissions(name) VALUES "
                "('categories.read'),('categories.manage') ON CONFLICT (name) DO NOTHING; INSERT INTO user_roles SELECT u.id,r.id FROM users u "
                "CROSS JOIN roles r WHERE u.email='" + email + "' AND r.name='acceptance'")
            env.update(ADMIN_INTEGRATION_EMAIL=email, ADMIN_INTEGRATION_PASSWORD=secret)
            # Separate run-owned actors; credentials exist only in child environment/memory.
            for actor in ('ADMIN', 'DEVELOPER', 'SOLE'):
                actor_email = schema + '-' + actor.lower() + '@example.test'
                actor_secret = secrets.token_urlsafe(24)
                create_user(binaries / 'create-user', env, actor_email, actor_secret)
                env['ADMIN_USERS_' + actor + '_EMAIL'] = actor_email
                env['ADMIN_USERS_' + actor + '_PASSWORD'] = actor_secret
            sql("INSERT INTO roles(name,is_system) VALUES ('developer',true); "
                "INSERT INTO user_roles SELECT u.id,r.id FROM users u CROSS JOIN roles r WHERE "
                "(u.email IN ('" + env['ADMIN_USERS_ADMIN_EMAIL'] + "','" + env['ADMIN_USERS_SOLE_EMAIL'] + "') AND r.name='admin') OR "
                "(u.email='" + env['ADMIN_USERS_DEVELOPER_EMAIL'] + "' AND r.name='developer')")
            require(sql("SELECT count(*) FROM role_permissions WHERE role_id=(SELECT id FROM roles WHERE name='acceptance')") == '0',
                    'Original category actor must start with zero grants')
            api = subprocess.Popen([str(binaries / 'api')], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
            processes.append(api)
            web = subprocess.Popen([str(ADMIN / 'node_modules/.bin/vite'), '--config', 'vite.acceptance.config.ts',
                                    '--host', '127.0.0.1', '--port', str(web_port), '--strictPort'], cwd=ADMIN,
                                   env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
            processes.append(web)
            client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
            for process, number, path in ((api, api_port, '/api/v1/health'), (web, web_port, '/__acceptance/categories')):
                deadline = time.monotonic() + 30
                while True:
                    require(process.poll() is None, 'Owned server exited during startup')
                    try:
                        with client.open('http://127.0.0.1:' + str(number) + path, timeout=1) as response:
                            require(response.status == 200, 'Readiness status failed')
                        break
                    except OSError:
                        require(time.monotonic() < deadline, 'Owned server readiness timed out')
                        time.sleep(0.1)
                owned_listener(process.pid, number, env)
            print('PASS preflight, owned schema/migrations/account/listeners; no API mocks', flush=True)
            # Reporter contains sanitized test names/status/counts only, no credentials or traces.
            browser = subprocess.Popen([str(ADMIN / 'node_modules/.bin/playwright'), 'test',
                                        '--config', 'playwright.integration.config.ts'], cwd=ADMIN, env=env, start_new_session=True)
            processes.append(browser)
            result_code = browser.wait(timeout=300)
            if result_code != 0:
                print(f'FAIL real browser suite exited with status {result_code}; '
                      'see Playwright pass/fail/skip counts above', flush=True)
    except Blocked as error:
        print('BLOCKED ' + str(error), flush=True)
        result_code = 2
    except Exception:
        print('BLOCKED integration runtime failure (details hidden)', flush=True)
        result_code = 2
    finally:
        # Restore signal defaults so a second signal cannot interrupt ordered teardown.
        signal.signal(signal.SIGTERM, signal.SIG_IGN)
        signal.signal(signal.SIGINT, signal.SIG_IGN)
        for process in reversed(processes):
            try:
                try:
                    os.killpg(process.pid, signal.SIGTERM)
                except ProcessLookupError:
                    pass
                try:
                    process.wait(timeout=15)
                except subprocess.TimeoutExpired:
                    os.killpg(process.pid, signal.SIGKILL)
                    process.wait(timeout=5)
                # Reap known parent, then ensure no live owned descendants retain listeners.
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                deadline = time.monotonic() + 5
                while True:
                    try:
                        os.killpg(process.pid, 0)
                    except ProcessLookupError:
                        break
                    require(time.monotonic() < deadline, 'Owned process group did not stop')
                    time.sleep(0.05)
            except Exception:
                cleanup_ok = False
                unconfirmed_processes.append(process.pid)
        if schema_created:
            try:
                require(cleanup_ok, 'Owned processes must stop before schema cleanup')
                # Never drop a different schema, even after a failed migration or changed search_path.
                env.pop('PGOPTIONS', None)
                owner = sql("SELECT pg_get_userbyid(nspowner) FROM pg_namespace WHERE nspname='" + schema + "'")
                require(owner == env['PGUSER'] and re.fullmatch(r'admin_acceptance_[0-9a-f]{24}', schema),
                        'Cleanup ownership mismatch')
                sql('DROP SCHEMA ' + schema + ' CASCADE')
                require(sql("SELECT count(*) FROM pg_namespace WHERE nspname='" + schema + "'") == '0',
                        'Schema cleanup readback failed')
                schema_created = False
            except Exception:
                cleanup_ok = False
        print('Cleanup: ' + ('PASS owned processes stopped; owned schema removed or never created' if cleanup_ok else 'FAIL manual owned-resource inspection required'), flush=True)
        if not cleanup_ok:
            if schema_created:
                print('Cleanup orphan schema (created or possibly remaining): ' + schema, flush=True)
            for pid in unconfirmed_processes:
                # Every tracked child was launched with start_new_session=True: PGID equals PID.
                print(f'Cleanup unconfirmed owned child: pid={pid} pgid={pid}', flush=True)
            if result_code == 0:
                result_code = 2
    return result_code


if __name__ == '__main__':
    sys.exit(main())
