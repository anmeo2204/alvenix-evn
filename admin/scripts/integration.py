#!/usr/bin/env python3
"""Final-QA only: isolated Admin/Go/Postgres/Chromium acceptance, no API mocks."""
import errno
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


def probe_port(number):
    with socket.socket() as listener:
        # Match server restart semantics: closed connections may remain in TIME_WAIT.
        # No SO_REUSEPORT: an active listener must still prevent bind/listen.
        listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        listener.bind(('127.0.0.1', number))
        listener.listen(1)


# Explicit phase assignment: new configured specs require a reviewed assignment.
PHASE_FILES = (
    ('session-users', ('catalog.spec.ts', 'session.spec.ts', 'users.spec.ts')),
    ('roles', ('roles.spec.ts',)),
)


def report_cases(report, discovery=False):
    cases = {}
    root = (ADMIN / 'tests/integration').resolve()

    def visit(suite):
        for spec in suite.get('specs', []):
            file = Path(spec['file'])
            file = file if file.is_absolute() else root / file
            try:
                relative = str(file.resolve().relative_to(root))
            except ValueError:
                raise Blocked('Discovery/report file outside integration testDir')
            require(relative.endswith('.spec.ts'), 'Unexpected integration spec extension')
            require(bool(spec.get('id')), 'Missing configured test identifier')
            for test in spec.get('tests', []):
                project = test.get('projectId', test.get('projectName', ''))
                require(bool(project), 'Missing configured project identifier')
                key = (spec['id'], project)
                require(key not in cases, 'Duplicate configured test identifier')
                results = test.get('results', [])
                status = 'discovered' if discovery else (results[-1]['status'] if results else 'unexecuted')
                cases[key] = {'file': relative, 'status': status}
        for child in suite.get('suites', []):
            visit(child)

    if discovery:
        require(not report.get('errors'), 'Playwright reported discovery errors')
    for suite in report.get('suites', []):
        visit(suite)
    require(bool(cases), 'Zero configured integration tests')
    return cases


def partition_cases(cases, phases=PHASE_FILES):
    discovered = {case['file'] for case in cases.values()}
    assigned = [file for _, files in phases for file in files]
    require(len(assigned) == len(set(assigned)), 'Duplicate/overlapping phase spec assignment')
    require(len({name for name, _ in phases}) == len(phases), 'Duplicate phase name')
    require(set(assigned) == discovered, 'Phase assignments must exactly cover configured discovery; unknown/missing spec')
    for name, files in phases:
        require(bool(files), 'Empty phase selection')
        selected = {key: case for key, case in cases.items() if case['file'] in files}
        require(bool(selected), 'Zero selected tests in phase')
        print(f'Phase {name}: configured files=' + ','.join(sorted(discovered)) + '; selected files=' + ','.join(sorted(files)) + f'; tests={len(selected)}', flush=True)
    print('Configured discovery files=' + ','.join(sorted(discovered)) + f'; tests={len(cases)}', flush=True)
    return [(name, files, {key: case for key, case in cases.items() if case['file'] in files})
            for name, files in phases]


def child_environment():
    return {k: v for k, v in os.environ.items()
            if k in ('PATH', 'HOME', 'TMPDIR', 'LANG', 'LC_ALL', 'CI', 'SystemRoot',
                     'ADMIN_CHROMIUM_EXECUTABLE_PATH')}


def chromium_preflight(env):
    if 'ADMIN_CHROMIUM_EXECUTABLE_PATH' in env:
        executable = env['ADMIN_CHROMIUM_EXECUTABLE_PATH']
    else:
        executable = run(['node', '--input-type=module', '-e',
                          "import {chromium} from '@playwright/test'; console.log(chromium.executablePath())"],
                         env, 'Chromium prerequisite')
    require(os.path.isfile(executable) and os.access(executable, os.X_OK),
            'Selected Chromium executable missing or not executable')
    run([executable, '--version'], env, 'Chromium runtime prerequisite')


def discover_phases():
    require((ADMIN / 'node_modules').is_dir(), 'Existing admin/node_modules required')
    env = child_environment()
    output = run([str(ADMIN / 'node_modules/.bin/playwright'), 'test', '--config',
                  'playwright.integration.config.ts', '--list', '--reporter=json'], env, 'Configured Playwright discovery')
    return partition_cases(report_cases(json.loads(output), discovery=True))


def read_browser_report(path, expected):
    report = json.loads(path.read_text())
    actual = report_cases(report)
    require(set(actual) == set(expected) and all(actual[key]['file'] == expected[key]['file'] for key in actual),
            'Executed test selection differs from configured phase discovery')
    return {
        'tests': len(actual),
        'errors': len(report.get('errors', [])),
        'unobserved': 0,
        'passed': sum(c['status'] == 'passed' for c in actual.values()),
        'failed': sum(c['status'] in ('failed', 'timedOut', 'interrupted') for c in actual.values()),
        'skipped': sum(c['status'] == 'skipped' for c in actual.values()),
        'unexecuted': sum(c['status'] not in ('passed', 'failed', 'timedOut', 'interrupted', 'skipped') for c in actual.values()),
    }


def run_phase(phase, files, expected):
    print(f"Phase {phase}: starting independent preflight/stack/schema", flush=True)
    counts = {"unobserved": 0, "errors": 0, "tests": len(expected), "passed": 0, "failed": 0, "skipped": 0, "unexecuted": len(expected)}
    processes = []
    schema_created = False
    schema = 'admin_acceptance_' + secrets.token_hex(12)
    cleanup_ok = True
    unconfirmed_processes = []
    result_code = 2
    env = {}
    sql = None
    checkpoint = 'preflight'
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
        env = child_environment()
        env.update(GOENV='off', GOTOOLCHAIN='local', PGHOST=str(address), PGPORT=str(db_port),
                   PGDATABASE='golang_core_test', PGUSER=user, PGCONNECT_TIMEOUT='3',
                   PGSSLMODE=options.get('sslmode', 'disable'), PGSERVICEFILE=os.devnull,
                   PGPASSFILE=os.devnull)
        password = urllib.parse.unquote(url.password) if url.password is not None else os.environ.get('PGPASSWORD', '')
        if password:
            env['PGPASSWORD'] = password
        checkpoint = 'chromium-preflight'
        chromium_preflight(env)
        checkpoint = 'go-version'
        run(['go', 'version'], env, 'Go prerequisite', BACKEND)
        checkpoint = 'goose-version'
        run(['goose', '-version'], env, 'Goose prerequisite')
        checkpoint = 'api-port-probe'
        probe_port(api_port)
        checkpoint = 'web-port-probe'
        probe_port(web_port)
        def execute(statement):
            return run(['psql', '-X', '-w', '-qAt', '-v', 'ON_ERROR_STOP=1'], env, 'SQL', input=statement)
        sql = execute
        checkpoint = 'database-identity-readonly'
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
        checkpoint = 'schema-and-migrations'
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
        migration_versions = [str(int(p.name.split('_')[0])) for p in sorted((BACKEND / 'migrations').glob('*.sql'))]
        require(sql('SELECT version_id FROM goose_db_version WHERE version_id>0 AND is_applied ORDER BY version_id').splitlines() == migration_versions,
                'Migration versions mismatch')
        require(sql("SELECT count(*) FROM pg_tables WHERE schemaname=current_schema() AND tablename IN "
                    "('users','sessions','roles','permissions','user_roles','role_permissions','categories')") == '7',
                'Required migrated tables missing')
        with tempfile.TemporaryDirectory(prefix='admin-acceptance-') as temp:
            checkpoint = 'build-and-bootstrap'
            binaries = Path(temp)
            for name in ('api', 'create-user', 'permission-sync'):
                run(['go', 'build', '-o', str(binaries / name), './cmd/' + name], env, 'Build ' + name, BACKEND)
            # Sync only the verified run schema, before starting any API/writer.
            run([str(binaries / 'permission-sync')], env, 'Run permission sync', BACKEND)
            # The product ships only developer; acceptance still exercises admin/editor/viewer
            # as fixture system roles (same bundles as backend rbactest).
            editor = ("'content.list','content.read','content.create','content.update','content.publish',"
                      "'categories.list','categories.read',"
                      "'categories.create','categories.update','categories.delete','categories.reorder',"
                      "'tags.list','tags.read','tags.create','tags.update','tags.delete',"
                      "'media.list','media.read','media.create','media.update'")
            viewer = "'content.list','content.read','categories.list','categories.read','tags.list','tags.read','media.list','media.read'"
            sql("INSERT INTO roles(name,description,is_system) VALUES ('admin','Fixture admin',true),"
                "('editor','Fixture editor',true),('viewer','Fixture viewer',true); "
                "INSERT INTO role_permissions SELECT r.id,p.id FROM roles r JOIN permissions p ON "
                "r.name='admin' OR (r.name='editor' AND p.name IN (" + editor + ")) OR "
                "(r.name='viewer' AND p.name IN (" + viewer + "))")
            email = schema + '@example.test'
            checkpoint = 'shared-actors'
            secret = secrets.token_urlsafe(24)
            create_user(binaries / 'create-user', env, email, secret)
            require(sql("SELECT count(*) FROM users WHERE email='" + email + "'") == '1', 'Run account readback failed')
            # Keep the original category actor/custom role initially without any grants.
            sql("INSERT INTO roles(name) VALUES ('acceptance'); INSERT INTO permissions(name) VALUES "
                "('categories.read'),('categories.create') ON CONFLICT (name) DO NOTHING; INSERT INTO user_roles SELECT u.id,r.id FROM users u "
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
            if phase == 'roles':
                checkpoint = 'roles-users-snapshot'
                users_snapshot_query = ("SELECT coalesce(json_agg(x ORDER BY x.id)::text,'[]') FROM "
                                        "(SELECT u.id,u.email,array_agg(ur.role_id ORDER BY ur.role_id) AS assignments "
                                        "FROM users u LEFT JOIN user_roles ur ON ur.user_id=u.id WHERE u.email IN ('" +
                                        "','".join(env['ADMIN_USERS_' + a + '_EMAIL'] for a in ('ADMIN', 'DEVELOPER', 'SOLE')) +
                                        "') GROUP BY u.id,u.email) x /* roles_users_snapshot */")
                users_snapshot = sql(users_snapshot_query)
                checkpoint = 'roles-admin-snapshot'
                admin_snapshot_query = "SELECT id::text || ':' || is_system::text FROM roles WHERE name='admin' /* roles_admin_snapshot */"
                admin_snapshot = sql(admin_snapshot_query)
                # Dedicated Roles actors never share Users lifecycle mutations or system-admin counts.
                for actor in ('MANAGER', 'TARGET', 'DEVELOPER'):
                    checkpoint = 'roles-actor-' + actor.lower()
                    actor_email = schema + '-roles-' + actor.lower() + '@example.test'
                    actor_secret = secrets.token_urlsafe(24)
                    create_user(binaries / 'create-user', env, actor_email, actor_secret)
                    env['ADMIN_ROLES_' + actor + '_EMAIL'] = actor_email
                    env['ADMIN_ROLES_' + actor + '_PASSWORD'] = actor_secret
                checkpoint = 'roles-legacy-developer'
                require(sql("WITH changed AS (UPDATE roles SET name='DeVeLoPeR', is_system=false WHERE name='developer' RETURNING id) "
                            "SELECT count(*) FROM changed") == '1', 'Legacy developer update must affect exactly one role')
                sql("INSERT INTO user_roles SELECT u.id,r.id FROM users u CROSS JOIN roles r WHERE "
                    "(u.email='" + env['ADMIN_ROLES_DEVELOPER_EMAIL'] + "' AND lower(r.name)='developer')")
                # Legacy privileged fixture role: API forbids adding protected mappings.
                checkpoint = 'roles-manager-mapping'
                sql("INSERT INTO roles(name) VALUES ('roles-acceptance-manager'); "
                    "INSERT INTO role_permissions SELECT r.id,p.id FROM roles r CROSS JOIN permissions p "
                    "WHERE r.name='roles-acceptance-manager' AND p.name IN ('roles.read','roles.manage','users.roles.read','users.roles.manage','categories.read'); "
                    "INSERT INTO user_roles SELECT u.id,r.id FROM users u CROSS JOIN roles r "
                    "WHERE u.email='" + env['ADMIN_ROLES_MANAGER_EMAIL'] + "' AND r.name='roles-acceptance-manager'")
                checkpoint = 'roles-invariant-readbacks'
                require(sql(users_snapshot_query) == users_snapshot and bool(users_snapshot), 'Users actor IDs or assignments changed')
                require(sql(admin_snapshot_query) == admin_snapshot and bool(admin_snapshot), 'System admin identity changed')
                require(sql("SELECT count(*)::text || ':' || bool_or(is_system)::text FROM roles WHERE lower(name)='developer'") == '1:false',
                        'Legacy developer readback mismatch')
                require(sql("SELECT count(DISTINCT u.id) FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN roles r ON r.id=ur.role_id "
                            "WHERE u.active AND r.name='admin' AND r.is_system") == '2', 'Initial system-admin holders changed')
                require(sql("SELECT string_agg(p.name,',' ORDER BY p.name) FROM permissions p JOIN role_permissions rp ON rp.permission_id=p.id "
                            "JOIN roles r ON r.id=rp.role_id WHERE r.name='roles-acceptance-manager'") ==
                        'categories.read,roles.manage,roles.read,users.roles.manage,users.roles.read', 'Roles manager mapping mismatch')
                require(sql("SELECT count(*) FROM user_roles ur JOIN users u ON u.id=ur.user_id WHERE u.email='" +
                            env['ADMIN_ROLES_TARGET_EMAIL'] + "'") == '0', 'Roles target must initially have no assignments')
                require(sql("SELECT count(*) FROM user_roles ur JOIN users u ON u.id=ur.user_id JOIN roles r ON r.id=ur.role_id WHERE u.email='" +
                            env['ADMIN_ROLES_MANAGER_EMAIL'] + "' AND r.name='roles-acceptance-manager'") == '1', 'Roles manager assignment missing')
                require(sql("SELECT count(*) FROM user_roles ur JOIN users u ON u.id=ur.user_id WHERE u.email='" +
                            env['ADMIN_ROLES_MANAGER_EMAIL'] + "'") == '1', 'Roles manager must hold only its legacy role')
                require(sql("SELECT count(*) FROM user_roles ur JOIN users u ON u.id=ur.user_id JOIN roles r ON r.id=ur.role_id "
                            "WHERE u.email LIKE '" + schema + "-roles-%' AND r.name='admin' AND r.is_system") == '0', 'Roles actors must not hold system admin')
                print('Roles fixture invariants: PASS (Users IDs/assignments, developer, manager, zero-grant target, two active admins)')
            checkpoint = 'category-invariant-and-servers'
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
            report_path = binaries / 'playwright-results.json'
            env['PLAYWRIGHT_JSON_OUTPUT_NAME'] = str(report_path)
            selections = [r'(^|/)' + re.escape(file) + '$' for file in files]
            browser = subprocess.Popen([str(ADMIN / 'node_modules/.bin/playwright'), 'test',
                                        '--config', 'playwright.integration.config.ts', '--reporter=list,json',
                                        *selections], cwd=ADMIN, env=env, start_new_session=True)
            processes.append(browser)
            counts['unexecuted'] = 0
            counts['unobserved'] = len(expected)
            checkpoint = 'browser-execution'
            result_code = browser.wait(timeout=300)
            try:
                counts = read_browser_report(report_path, expected)
                if counts['errors'] or counts['failed'] or counts['skipped'] or counts['unexecuted'] or counts['passed'] != len(expected):
                    if result_code == 0:
                        result_code = 2
            except Exception:
                counts['errors'] += 1
                print(f'Phase {phase}: BLOCKED missing/invalid complete browser report', flush=True)
                if result_code == 0:
                    result_code = 2
            if result_code != 0:
                print(f'FAIL real browser suite exited with status {result_code}; '
                      'see Playwright pass/fail/skip counts above', flush=True)
    except Blocked as error:
        print('BLOCKED ' + str(error), flush=True)
        result_code = 2
    except Exception as error:
        # Only fixed checkpoints and allowlisted class names; never exception text/args.
        kind = type(error).__name__
        if kind not in ('OSError', 'TimeoutExpired', 'ValueError', 'TypeError', 'KeyError',
                        'NameError', 'RuntimeError', 'FileNotFoundError', 'PermissionError'):
            kind = 'Exception'
        code = error.errno if isinstance(error, OSError) else None
        detail = f'; errno={code} {errno.errorcode[code]}' if type(code) is int and code in errno.errorcode else ''
        print(f'BLOCKED integration runtime failure at {checkpoint} ({kind}{detail}; details hidden)', flush=True)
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
    print(f"Phase {phase}: tests={counts['tests']} passed={counts['passed']} failed={counts['failed']} "
          f"skipped={counts['skipped']} unexecuted={counts['unexecuted']} unobserved={counts.get('unobserved', 0)} errors={counts['errors']} exit={result_code} cleanup={'PASS' if cleanup_ok else 'FAIL'}", flush=True)
    return {**counts, 'exit': result_code, 'cleanup': cleanup_ok}


def main():
    totals = dict(tests=0, passed=0, failed=0, skipped=0, unexecuted=0, unobserved=0, errors=0)
    try:
        phases = discover_phases()
    except Exception as error:
        reason = str(error) if isinstance(error, Blocked) else 'Configured discovery/partition failed (details hidden)'
        print('BLOCKED ' + reason, flush=True)
        for name, _ in PHASE_FILES:
            print(f'Phase {name}: BLOCKED unexecuted; discovery/counts unavailable; cleanup=not-started', flush=True)
        print('Aggregate: counts=unavailable exit=2 cleanup=not-started', flush=True)
        return 2
    code = 0
    cleanup = True
    for index, (name, files, expected) in enumerate(phases):
        result = run_phase(name, files, expected)
        for key in totals:
            totals[key] += result.get(key, 0)
        cleanup = cleanup and result['cleanup']
        code = result['exit'] or (2 if not result['cleanup'] or result.get('errors', 0) or result.get('unobserved', 0) or result['failed'] or result['tests'] != len(expected) or result['skipped'] or result['unexecuted'] or result['passed'] != len(expected) else 0)
        if code:
            for pending, _, pending_cases in phases[index + 1:]:
                print(f'Phase {pending}: BLOCKED unexecuted after earlier phase failure; tests={len(pending_cases)} cleanup=not-started', flush=True)
                totals['tests'] += len(pending_cases)
                totals['unexecuted'] += len(pending_cases)
            break
    print('Aggregate: ' + ' '.join(f'{key}={value}' for key, value in totals.items()) +
          f" exit={code} cleanup={'PASS' if cleanup else 'FAIL'}", flush=True)
    return code


if __name__ == '__main__':
    sys.exit(main())
