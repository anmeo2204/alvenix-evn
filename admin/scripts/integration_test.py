"""Runner reporting tests only; all subprocess, network, signal and socket effects are stubbed."""
import contextlib
import io
import json
import unittest
from unittest.mock import MagicMock, patch

import integration


class ReportingTests(unittest.TestCase):
    def exercise(self, browser_status=0, missing_tool=False, orphan_pid=None,
                 drop_failure=False, create_failure=False):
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
            process = Process([101, 202, 303][len(processes)])
            processes.append(process)
            return process

        def killpg(pid, _signal):
            if pid == orphan_pid:
                raise PermissionError('private error must not be printed')
            raise ProcessLookupError()

        def run(_args, _env, label, cwd=None, input=None):
            calls.append(label)
            if label == 'Chromium prerequisite':
                return '/stub/chromium'
            if input is None:
                return ''
            statements.append(input)
            if input.startswith('CREATE SCHEMA') and create_failure:
                raise integration.Blocked('SQL failed (output hidden)')
            if input.startswith('DROP SCHEMA') and drop_failure:
                raise integration.Blocked('SQL failed (output hidden)')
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

        connection = f'postgresql://{user}:private_password@127.0.0.1:5432/golang_core_test?sslmode=disable'
        env = {'IDENTITY_TEST_DATABASE_URL': connection, 'ADMIN_INTEGRATION_DB_USER': user}
        response = MagicMock()
        response.__enter__.return_value.status = 200
        opener = MagicMock()
        opener.open.return_value = response
        with contextlib.ExitStack() as stack:
            stack.enter_context(patch.dict(integration.os.environ, env, clear=True))
            stack.enter_context(patch.object(integration.signal, 'signal'))
            stack.enter_context(patch.object(integration.secrets, 'token_hex', return_value='a' * 24))
            stack.enter_context(patch.object(integration.shutil, 'which', return_value=None if missing_tool else '/stub/tool'))
            stack.enter_context(patch.object(integration.socket, 'socket'))
            stack.enter_context(patch.object(integration, 'run', side_effect=run))
            stack.enter_context(patch.object(integration, 'create_user', side_effect=lambda *_: calls.append('Create run actor')))
            stack.enter_context(patch.object(integration, 'owned_listener'))
            stack.enter_context(patch.object(integration.tempfile, 'TemporaryDirectory', return_value=contextlib.nullcontext('/stub/binaries')))
            stack.enter_context(patch.object(integration.subprocess, 'Popen', side_effect=popen))
            stack.enter_context(patch.object(integration.urllib.request, 'build_opener', return_value=opener))
            stack.enter_context(patch.object(integration.os, 'killpg', side_effect=killpg))
            stack.enter_context(contextlib.redirect_stdout(output))
            status = integration.main()
        if not missing_tool and not create_failure:
            self.assertLess(calls.index('Migration Up'), calls.index('Run RBAC bootstrap'))
            self.assertLess(calls.index('Run RBAC bootstrap'), calls.index('Create run actor'))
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


if __name__ == '__main__':
    unittest.main()
