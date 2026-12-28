"""Runner tests: stubbed stacks and isolated ephemeral loopback socket probes only."""
import contextlib
import errno
import io
import json
import socket
import unittest
from unittest.mock import MagicMock, patch

import integration


class ReportingTests(unittest.TestCase):
    def exercise(self, browser_status=0, missing_tool=False, orphan_pid=None,
                 drop_failure=False, create_failure=False, roles_invariant_failure=False, browser_counts=None, phase='roles', report_failure=False, chromium_path=None, runtime_failure=None):
        schema = 'admin_acceptance_' + 'a' * 24
        user = 'private_operator'
        statements = []
        calls = []
        output = io.StringIO()
        processes = []

        class Process:
            def __init__(self, pid):
                self.pid = pid
                self.reported = False

            def poll(self):
                return None

            def wait(self, timeout):
                if self.pid == 303:
                    if not self.reported:
                        print('Playwright: 1 passed / 1 failed / 0 skipped' if browser_status
                              else 'Playwright: 1 passed / 0 failed / 0 skipped')
                        self.reported = True
                    return browser_status
                return 0

        def popen(*_args, **kwargs):
            self.assertTrue(kwargs['start_new_session'])
            if chromium_path is not None:
                self.assertEqual(kwargs['env']['ADMIN_CHROMIUM_EXECUTABLE_PATH'], chromium_path)
            process = Process([101, 202, 303][len(processes)])
            processes.append(process)
            return process

        def killpg(pid, _signal):
            if pid == orphan_pid:
                raise PermissionError('private error must not be printed')
            raise ProcessLookupError()

        def run(_args, _env, label, cwd=None, input=None):
            calls.append(label)
            if chromium_path is not None:
                self.assertEqual(_env['ADMIN_CHROMIUM_EXECUTABLE_PATH'], chromium_path)
                self.assertNotEqual(label, 'Chromium prerequisite')
                if label == 'Chromium runtime prerequisite':
                    self.assertEqual(_args, [chromium_path, '--version'])
            if label == 'Chromium prerequisite':
                return '/stub/chromium'
            if input is None:
                return ''
            statements.append(input)
            if input.startswith('CREATE SCHEMA') and create_failure:
                raise integration.Blocked('SQL failed (output hidden)')
            if input.startswith('DROP SCHEMA') and drop_failure:
                raise integration.Blocked('SQL failed (output hidden)')
            if 'roles_users_snapshot' in input:
                if runtime_failure == 'snapshot':
                    raise ValueError('private error ' + connection)
                return 'users-ids-and-assignments'
            if 'roles_admin_snapshot' in input:
                return 'system-admin-id:true'
            if input.startswith('WITH changed AS'):
                if runtime_failure == 'legacy':
                    raise TypeError('private error ' + connection)
                return '0' if roles_invariant_failure else '1'
            if 'bool_or(is_system)' in input:
                return '1:false'
            if 'count(DISTINCT u.id)' in input:
                return '2'
            if 'string_agg(p.name' in input:
                return 'categories.read,roles.manage,roles.read,users.roles.manage,users.roles.read'
            if input.startswith('SELECT count(*) FROM user_roles'):
                return '0' if ('-roles-target@' in input or 'LIKE' in input) else '1'
            if 'json_build_object' in input:
                return json.dumps({'database': 'golang_core_test', 'user': user,
                                   'session_user': user, 'server': '127.0.0.1',
                                   'client': '127.0.0.1', 'port': 5432,
                                   'recovery': False, 'readonly': 'off', 'create': True})
            if 'current_schema() ||' in input:
                return f'{schema}:{schema}:{user}'
            if input.startswith('SELECT version_id'):
                return '\n'.join(str(int(p.name.split('_')[0])) for p in
                                 sorted((integration.BACKEND / 'migrations').glob('*.sql')))
            if 'FROM pg_tables' in input:
                return '7'
            if input.startswith('SELECT count(*) FROM role_permissions'):
                return '0'
            if 'FROM users WHERE email=' in input:
                return '1'
            if input.startswith('SELECT pg_get_userbyid'):
                return user
            if input.startswith('SELECT count(*) FROM pg_namespace'):
                return '0'
            return ''

        def create_actor(_binary, _env, email, _password):
            calls.append('Create run actor')
            if runtime_failure == 'actor' and '-roles-manager@' in email:
                raise OSError('private error ' + connection)

        connection = f'postgresql://{user}:private_password@127.0.0.1:5432/golang_core_test?sslmode=disable'
        env = {'IDENTITY_TEST_DATABASE_URL': connection, 'ADMIN_INTEGRATION_DB_USER': user}
        if chromium_path is not None:
            env['ADMIN_CHROMIUM_EXECUTABLE_PATH'] = chromium_path
        response = MagicMock()
        response.__enter__.return_value.status = 200
        opener = MagicMock()
        opener.open.return_value = response
        with contextlib.ExitStack() as stack:
            stack.enter_context(patch.dict(integration.os.environ, env, clear=True))
            stack.enter_context(patch.object(integration.signal, 'signal'))
            stack.enter_context(patch.object(integration.secrets, 'token_hex', return_value='a' * 24))
            stack.enter_context(patch.object(integration.shutil, 'which', return_value=None if missing_tool else '/stub/tool'))
            fake_socket = stack.enter_context(patch.object(integration.socket, 'socket'))
            if runtime_failure == 'api-port':
                fake_socket.return_value.__enter__.return_value.bind.side_effect = OSError(
                    errno.EADDRINUSE, 'private error ' + connection)
            stack.enter_context(patch.object(integration, 'run', side_effect=run))
            stack.enter_context(patch.object(integration.os.path, 'isfile', return_value=True))
            stack.enter_context(patch.object(integration.os, 'access', return_value=True))
            stack.enter_context(patch.object(integration, 'create_user', side_effect=create_actor))
            stack.enter_context(patch.object(integration, 'owned_listener'))
            stack.enter_context(patch.object(integration.tempfile, 'TemporaryDirectory', return_value=contextlib.nullcontext('/stub/binaries')))
            stack.enter_context(patch.object(integration.subprocess, 'Popen', side_effect=popen))
            stack.enter_context(patch.object(integration.urllib.request, 'build_opener', return_value=opener))
            stack.enter_context(patch.object(integration.os, 'killpg', side_effect=killpg))
            stack.enter_context(patch.object(integration, 'read_browser_report', side_effect=integration.Blocked('report hidden') if report_failure else None, return_value=browser_counts or {
                'errors': 0, 'tests': 1, 'passed': 0 if browser_status else 1, 'failed': 1 if browser_status else 0,
                'skipped': 0, 'unexecuted': 0}))
            stack.enter_context(contextlib.redirect_stdout(output))
            result = integration.run_phase(phase, ('roles.spec.ts',), {'test-id': {'file': 'roles.spec.ts'}})
            status = result['exit']
        if not missing_tool and not create_failure and runtime_failure != 'api-port':
            self.assertLess(calls.index('Migration Up'), calls.index('Run permission sync'))
            self.assertLess(calls.index('Run permission sync'), calls.index('Create run actor'))
        text = output.getvalue()
        for secret in (connection, user, 'private_password', 'private error'):
            self.assertNotIn(secret, text)
        return status, text, statements, processes

    def test_bootstrap_precedes_actor_writes_and_category_actor_remains_unprivileged(self):
        status, _, statements, _ = self.exercise()
        self.assertEqual(status, 0)
        category = next(s for s in statements if "INSERT INTO roles(name) VALUES ('acceptance')" in s)
        self.assertIn('ON CONFLICT (name) DO NOTHING', category)
        self.assertNotIn('role_permissions', category)
        self.assertTrue(any("SELECT count(*) FROM role_permissions" in s for s in statements))
        self.assertTrue(any("INSERT INTO roles(name,is_system) VALUES ('developer',true)" in s for s in statements))

    def test_chromium_override_reaches_both_phase_preflights_and_children(self):
        for phase in ('session-users', 'roles'):
            with self.subTest(phase=phase):
                status, _, _, processes = self.exercise(phase=phase, chromium_path='/stub/approved chromium')
                self.assertEqual(status, 0)
                self.assertEqual(len(processes), 3)

    def test_roles_fixtures_preserve_users_and_initial_admin_invariants(self):
        status, text, statements, _ = self.exercise()
        self.assertEqual(status, 0)
        self.assertIn('Roles fixture invariants: PASS', text)
        update = next(s for s in statements if s.startswith('WITH changed AS'))
        self.assertIn("WHERE name='developer' RETURNING id", update)
        self.assertIn("name='DeVeLoPeR', is_system=false", update)
        snapshots = [s for s in statements if 'roles_users_snapshot' in s]
        self.assertEqual(len(snapshots), 2)
        self.assertEqual(snapshots[0], snapshots[1])
        mapping = next(s for s in statements if "INSERT INTO roles(name) VALUES ('roles-acceptance-manager')" in s)
        self.assertIn("p.name IN ('roles.read','roles.manage','users.roles.read','users.roles.manage','categories.read')", mapping)
        self.assertNotIn("r.name='admin'", mapping)
        self.assertTrue(any('count(DISTINCT u.id)' in s for s in statements))
        self.assertTrue(any('bool_or(is_system)' in s for s in statements))

    def test_roles_fixture_readback_failure_blocks_before_servers_and_cleans_schema(self):
        status, text, statements, processes = self.exercise(roles_invariant_failure=True)
        self.assertEqual(status, 2)
        self.assertIn('Legacy developer update must affect exactly one role', text)
        self.assertEqual(processes, [])
        self.assertTrue(any(s.startswith('DROP SCHEMA') for s in statements))

    def test_roles_runtime_diagnostics_are_bounded_secret_safe_and_preserve_cleanup(self):
        for failure, checkpoint, kind in (('snapshot', 'roles-users-snapshot', 'ValueError'),
                                           ('actor', 'roles-actor-manager', 'OSError'),
                                           ('legacy', 'roles-legacy-developer', 'TypeError')):
            with self.subTest(failure=failure):
                status, text, statements, processes = self.exercise(runtime_failure=failure)
                self.assertEqual(status, 2)
                self.assertIn(f'runtime failure at {checkpoint} ({kind}; details hidden)', text)
                self.assertIn('unexecuted=1', text)
                self.assertIn('Cleanup: PASS', text)
                self.assertEqual(processes, [])
                self.assertTrue(any(s.startswith('DROP SCHEMA') for s in statements))

    def test_busy_port_reports_safe_errno_before_database_or_servers(self):
        status, text, statements, processes = self.exercise(runtime_failure='api-port')
        self.assertEqual(status, 2)
        self.assertIn(f'at api-port-probe (OSError; errno={errno.EADDRINUSE} EADDRINUSE; details hidden)', text)
        self.assertIn('unexecuted=1', text)
        self.assertIn('Cleanup: PASS', text)
        self.assertEqual(statements, [])
        self.assertEqual(processes, [])

    def test_existing_phase_retains_original_fixtures_only(self):
        status, text, statements, _ = self.exercise(phase='session-users')
        self.assertEqual(status, 0)
        self.assertNotIn('Roles fixture invariants', text)
        self.assertFalse(any('roles-acceptance-manager' in s or 'DeVeLoPeR' in s for s in statements))

    def test_phase_exit_zero_cannot_pass_skips_zero_tests_or_global_errors(self):
        for counts in (dict(tests=1, passed=0, failed=0, skipped=1, unexecuted=0, errors=0),
                       dict(tests=0, passed=0, failed=0, skipped=0, unexecuted=0, errors=0),
                       dict(tests=1, passed=1, failed=0, skipped=0, unexecuted=0, errors=1)):
            with self.subTest(counts=counts):
                code, text, _, _ = self.exercise(browser_counts=counts)
                self.assertEqual(code, 2)
                self.assertIn('Cleanup: PASS', text)
                self.assertIn(f"skipped={counts['skipped']}", text)

    def test_missing_report_counts_are_unobserved_and_never_reported_as_pass_or_unexecuted(self):
        code, text, _, _ = self.exercise(report_failure=True)
        self.assertEqual(code, 2)
        self.assertIn('passed=0 failed=0 skipped=0 unexecuted=0 unobserved=1 errors=1', text)
        self.assertIn('Cleanup: PASS', text)

    def test_success_retains_reporter_counts_and_cleanup(self):
        status, text, _, _ = self.exercise()
        self.assertEqual(status, 0)
        self.assertIn('1 passed / 0 failed / 0 skipped', text)
        self.assertIn('Cleanup: PASS', text)
        self.assertNotIn('orphan schema', text)

    def test_executed_assertion_failure_preserves_original_exit_and_counts(self):
        for exit_code in (1, 7):
            with self.subTest(exit_code=exit_code):
                status, text, _, _ = self.exercise(browser_status=exit_code)
                self.assertEqual(status, exit_code)
                self.assertIn(f'FAIL real browser suite exited with status {exit_code}', text)
                self.assertIn('1 passed / 1 failed / 0 skipped', text)
                self.assertIn('Cleanup: PASS', text)
                self.assertNotIn('BLOCKED', text)

    def test_missing_prerequisite_is_blocked_without_orphan_identifiers(self):
        status, text, statements, processes = self.exercise(missing_tool=True)
        self.assertEqual(status, 2)
        self.assertIn('BLOCKED Required tool missing', text)
        self.assertNotIn('orphan schema', text)
        self.assertNotIn('unconfirmed owned child', text)
        self.assertEqual(statements, [])
        self.assertEqual(processes, [])

    def test_failed_schema_cleanup_reports_only_generated_schema(self):
        status, text, _, _ = self.exercise(drop_failure=True)
        self.assertEqual(status, 2)
        self.assertIn('Cleanup: FAIL', text)
        self.assertIn('orphan schema (created or possibly remaining): admin_acceptance_' + 'a' * 24, text)
        self.assertNotIn('unconfirmed owned child', text)

    def test_unconfirmed_stop_reports_exact_pid_and_group_and_retains_schema(self):
        status, text, statements, _ = self.exercise(orphan_pid=202)
        self.assertEqual(status, 2)
        self.assertIn('unconfirmed owned child: pid=202 pgid=202', text)
        self.assertNotIn('pid=101', text)
        self.assertNotIn('pid=303', text)
        self.assertIn('orphan schema', text)
        self.assertFalse(any(s.startswith('DROP SCHEMA') for s in statements))

    def test_cleanup_failure_does_not_reclassify_browser_failure_as_blocked(self):
        status, text, _, _ = self.exercise(browser_status=7, orphan_pid=303)
        self.assertEqual(status, 7)
        self.assertIn('FAIL real browser suite exited with status 7', text)
        self.assertIn('Cleanup: FAIL', text)
        self.assertIn('pid=303 pgid=303', text)
        self.assertNotIn('BLOCKED', text)

    def test_uncertain_create_reports_possible_orphan_when_cleanup_also_fails(self):
        status, text, _, _ = self.exercise(create_failure=True, drop_failure=True)
        self.assertEqual(status, 2)
        self.assertIn('BLOCKED SQL failed', text)
        self.assertIn('orphan schema', text)
        self.assertNotIn('unconfirmed owned child', text)


class PortProbeTests(unittest.TestCase):
    def test_closed_server_connection_does_not_block_next_phase_probe(self):
        with socket.socket() as server, socket.socket() as client:
            server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            server.bind(('127.0.0.1', 0))
            address = server.getsockname()
            server.listen(1)
            client.settimeout(2)
            client.connect(address)
            accepted, _ = server.accept()
            accepted.close()  # Server actively closes, leaving its connection in TIME_WAIT.
            self.assertEqual(client.recv(1), b'')
        with socket.socket() as old_probe:
            with self.assertRaises(OSError) as raised:
                old_probe.bind(address)
            self.assertEqual(raised.exception.errno, errno.EADDRINUSE)
        integration.probe_port(address[1])
        integration.probe_port(address[1])

    def test_active_listener_still_blocks_probe_with_and_without_reuseaddr(self):
        for reuse in (False, True):
            with self.subTest(reuse=reuse), socket.socket() as server:
                if reuse:
                    server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
                server.bind(('127.0.0.1', 0))
                server.listen(1)
                with self.assertRaises(OSError) as raised:
                    integration.probe_port(server.getsockname()[1])
                self.assertEqual(raised.exception.errno, errno.EADDRINUSE)


class ChromiumTests(unittest.TestCase):
    def test_override_survives_sanitized_discovery_without_secret_environment(self):
        env = {'ADMIN_CHROMIUM_EXECUTABLE_PATH': '/stub/approved chromium',
               'DATABASE_URL': 'private', 'NODE_OPTIONS': 'private'}
        with patch.dict(integration.os.environ, env, clear=True), \
                patch.object(integration, 'run', return_value='{}') as run, \
                patch.object(integration, 'report_cases', return_value={}), \
                patch.object(integration, 'partition_cases', return_value=[]) as partition, \
                patch.object(integration.Path, 'is_dir', return_value=True):
            self.assertEqual(integration.discover_phases(), [])
        self.assertEqual(run.call_args.args[1], {'ADMIN_CHROMIUM_EXECUTABLE_PATH': env['ADMIN_CHROMIUM_EXECUTABLE_PATH']})
        partition.assert_called_once()

    def test_selected_path_is_checked_and_versioned_for_override_and_default(self):
        for override in (None, '/stub/approved chromium'):
            env = {} if override is None else {'ADMIN_CHROMIUM_EXECUTABLE_PATH': override}
            selected = override or '/stub/bundled'
            with self.subTest(override=override), \
                    patch.object(integration, 'run', return_value='/stub/bundled') as run, \
                    patch.object(integration.os.path, 'isfile', return_value=True) as isfile, \
                    patch.object(integration.os, 'access', return_value=True) as access:
                integration.chromium_preflight(env)
                isfile.assert_called_once_with(selected)
                access.assert_called_once_with(selected, integration.os.X_OK)
                self.assertEqual(run.call_args.args, ([selected, '--version'], env, 'Chromium runtime prerequisite'))
                self.assertEqual(run.call_count, 2 if override is None else 1)

    def test_invalid_override_blocks_without_bundled_fallback_or_version_call(self):
        for path, exists, executable in (('/stub/missing', False, False),
                                         ('/stub/nonexecutable', True, False), ('', False, False)):
            with self.subTest(path=path), \
                    patch.object(integration, 'run') as run, \
                    patch.object(integration.os.path, 'isfile', return_value=exists), \
                    patch.object(integration.os, 'access', return_value=executable):
                with self.assertRaisesRegex(integration.Blocked, 'Selected Chromium executable missing or not executable'):
                    integration.chromium_preflight({'ADMIN_CHROMIUM_EXECUTABLE_PATH': path})
                run.assert_not_called()


class PhaseTests(unittest.TestCase):
    def cases(self):
        return {('catalog', 'real-chromium'): {'file': 'catalog.spec.ts'},
                ('session', 'real-chromium'): {'file': 'session.spec.ts'},
                ('users1', 'real-chromium'): {'file': 'users.spec.ts'},
                ('users2', 'real-chromium'): {'file': 'users.spec.ts'},
                ('roles', 'real-chromium'): {'file': 'roles.spec.ts'}}

    def report(self, status='passed', file='roles.spec.ts', results=True):
        return {'suites': [{'specs': [{'id': 'roles', 'file': file, 'tests': [
            {'projectId': 'real-chromium', 'results': [{'status': status}] if results else []}]}]}]}

    def test_partition_is_exact_disjoint_nonempty_and_keeps_all_configured_cases(self):
        with contextlib.redirect_stdout(io.StringIO()):
            phases = integration.partition_cases(self.cases())
        self.assertEqual([(name, len(cases)) for name, _, cases in phases], [('session-users', 4), ('roles', 1)])
        self.assertEqual(set().union(*(set(cases) for _, _, cases in phases)), set(self.cases()))
        self.assertFalse(set(phases[0][2]) & set(phases[1][2]))

    def test_rejects_unknown_missing_duplicate_overlapping_and_empty_assignments(self):
        variants = [({}, integration.PHASE_FILES),
                    ({**self.cases(), ('future', 'project'): {'file': 'future.spec.ts'}}, integration.PHASE_FILES),
                    ({k: v for k, v in self.cases().items() if v['file'] != 'roles.spec.ts'}, integration.PHASE_FILES),
                    (self.cases(), (('one', ('roles.spec.ts',)), ('two', ('roles.spec.ts',)))),
                    (self.cases(), (('one', ('session.spec.ts', 'users.spec.ts', 'roles.spec.ts')), ('two', ()))),
                    (self.cases(), (('same', ('session.spec.ts', 'users.spec.ts')), ('same', ('roles.spec.ts',))))]
        for cases, phases in variants:
            with self.subTest(phases=phases), self.assertRaises(integration.Blocked), contextlib.redirect_stdout(io.StringIO()):
                integration.partition_cases(cases, phases)

    def test_authoritative_discovery_uses_configured_projects_without_file_filters(self):
        report = self.report(results=False)
        report['suites'][0]['specs'] += [
            {'id': name, 'file': name + '.spec.ts', 'tests': [{'projectId': 'real-chromium', 'results': []}]}
            for name in ('catalog', 'session', 'users')]
        with patch.object(integration, 'run', return_value=json.dumps(report)) as run, contextlib.redirect_stdout(io.StringIO()):
            phases = integration.discover_phases()
        args = run.call_args.args[0]
        self.assertIn('--list', args)
        self.assertIn('playwright.integration.config.ts', args)
        self.assertNotIn('--project', args)
        self.assertEqual(len(phases), 2)

    def test_report_rejects_zero_duplicates_outside_paths_and_global_discovery_errors(self):
        for report in ({'suites': []}, {'errors': [{'message': 'hidden'}]}, self.report(file='../outside.spec.ts')):
            with self.assertRaises(integration.Blocked):
                integration.report_cases(report, discovery=True)
        report = self.report()
        report['suites'].append(report['suites'][0])
        with self.assertRaises(integration.Blocked):
            integration.report_cases(report)

    def test_execution_counts_pass_fail_skip_and_unexecuted_without_trusting_exit_zero(self):
        for status, field in [('passed', 'passed'), ('failed', 'failed'), ('timedOut', 'failed'),
                              ('interrupted', 'failed'), ('skipped', 'skipped')]:
            with self.subTest(status=status):
                path = MagicMock()
                path.read_text.return_value = json.dumps(self.report(status))
                counts = integration.read_browser_report(path, {('roles', 'real-chromium'): {'file': 'roles.spec.ts'}})
                self.assertEqual(counts['tests'], 1)
                self.assertEqual(counts[field], 1)
        path.read_text.return_value = json.dumps(self.report(results=False))
        self.assertEqual(integration.read_browser_report(path, {('roles', 'real-chromium'): {'file': 'roles.spec.ts'}})['unexecuted'], 1)
        with self.assertRaises(integration.Blocked):
            integration.read_browser_report(path, {('other', 'real-chromium'): {'file': 'roles.spec.ts'}})

    def main_run(self, first=None, second=None):
        events = []
        results = [first or dict(tests=4, passed=4, failed=0, skipped=0, unexecuted=0, exit=0, cleanup=True),
                   second or dict(tests=1, passed=1, failed=0, skipped=0, unexecuted=0, exit=0, cleanup=True)]
        def phase(name, _files, _cases):
            events.extend([name + ':preflight', name + ':run', name + ':stop', name + ':cleanup'])
            return results[len(events) // 4 - 1]
        output = io.StringIO()
        with contextlib.redirect_stdout(output):
            phases = integration.partition_cases(self.cases())
            with patch.object(integration, 'discover_phases', return_value=phases), patch.object(integration, 'run_phase', side_effect=phase):
                code = integration.main()
        return code, output.getvalue(), events

    def test_phases_are_serial_and_cleanup_completes_before_next_preflight(self):
        code, output, events = self.main_run()
        self.assertEqual(code, 0)
        self.assertEqual(events, ['session-users:preflight', 'session-users:run', 'session-users:stop', 'session-users:cleanup',
                                  'roles:preflight', 'roles:run', 'roles:stop', 'roles:cleanup'])
        self.assertIn('Aggregate: tests=5 passed=5 failed=0 skipped=0 unexecuted=0 unobserved=0 errors=0 exit=0 cleanup=PASS', output)

    def test_first_failure_skip_zero_and_cleanup_stop_later_phase_and_survive_aggregation(self):
        for change in ({'exit': 7, 'passed': 3, 'failed': 1}, {'passed': 3, 'skipped': 1},
                       {'passed': 0, 'tests': 0}, {'cleanup': False}, {'passed': 3, 'unexecuted': 1}):
            first = dict(tests=4, passed=4, failed=0, skipped=0, unexecuted=0, exit=0, cleanup=True)
            first.update(change)
            code, output, events = self.main_run(first=first)
            self.assertNotEqual(code, 0)
            self.assertEqual(code, change.get('exit', 2))
            self.assertEqual(len(events), 4)
            self.assertIn('Phase roles: BLOCKED unexecuted', output)

    def test_later_failure_is_not_overwritten_by_earlier_success(self):
        second = dict(tests=1, passed=0, failed=1, skipped=0, unexecuted=0, exit=7, cleanup=False)
        code, output, events = self.main_run(second=second)
        self.assertEqual(code, 7)
        self.assertEqual(len(events), 8)
        self.assertIn('passed=4 failed=1', output)
        self.assertIn('exit=7 cleanup=FAIL', output)

    def test_discovery_failure_starts_no_stack(self):
        with patch.object(integration, 'discover_phases', side_effect=integration.Blocked('private error')), patch.object(integration, 'run_phase') as phase, contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(integration.main(), 2)
            phase.assert_not_called()


if __name__ == '__main__':
    unittest.main()
