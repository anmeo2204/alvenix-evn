#!/usr/bin/env python3
"""Exercise the real binaries in an isolated schema of a dedicated local test DB."""

import http.cookiejar
import json
import os
from pathlib import Path
import pty
import secrets
import select
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request


ROOT = Path(__file__).resolve().parents[1]


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def run(args, env, label, input=None):
    # Do not print subprocess output: driver/CLI failures may contain credentials.
    result = subprocess.run(args, cwd=ROOT, env=env, input=input,
                            capture_output=True, text=True, timeout=180)
    require(result.returncode == 0, label + " failed (output hidden)")
    return result.stdout.strip()


def create_user(binary, env, password):
    master, slave = pty.openpty()
    process = None
    try:
        process = subprocess.Popen([str(binary), "-email", "smoke@example.test"],
                                   env=env, stdin=slave, stdout=slave, stderr=slave)
        os.close(slave)
        slave = None
        output = b""
        prompts = [b"Password: ", b"Confirm password: "]
        deadline = time.monotonic() + 20
        while prompts:
            require(time.monotonic() < deadline, "create-user prompt timed out")
            readable, _, _ = select.select([master], [], [], 0.1)
            if not readable:
                require(process.poll() is None, "create-user exited before prompting")
                continue
            try:
                chunk = os.read(master, 4096)
            except OSError:
                chunk = b""
            require(chunk, "create-user terminal closed before prompting")
            output += chunk
            if prompts[0] in output:
                # Wait for each prompt before sending; ReadPassword disables echo.
                os.write(master, (password + "\n").encode())
                output = b""
                prompts.pop(0)
        require(process.wait(timeout=20) == 0, "create-user failed (output hidden)")
    finally:
        if process is not None and process.poll() is None:
            process.kill()
            process.wait()
        os.close(master)
        if slave is not None:
            os.close(slave)


def smoke():
    connection = os.environ.get("IDENTITY_TEST_DATABASE_URL", "")
    url = urllib.parse.urlsplit(connection)
    require(url.scheme in ("postgres", "postgresql")
            and url.hostname in ("127.0.0.1", "localhost", "::1")
            and url.path == "/golang_core_test" and not url.fragment,
            "Set IDENTITY_TEST_DATABASE_URL to a dedicated local golang_core_test DB")
    # Reject host/service/options overrides, multi-host URLs and fallback targets.
    query = urllib.parse.parse_qsl(url.query, keep_blank_values=True)
    require(all(key in ("sslmode", "connect_timeout") for key, _ in query),
            "Test DB URL permits only sslmode/connect_timeout query options")
    for tool in ("go", "goose", "psql"):
        require(shutil.which(tool), "Required tool missing: " + tool)
    # Do not inherit a production configuration or PostgreSQL service file.
    env = {key: value for key, value in os.environ.items()
           if not key.startswith(("PG", "DB_", "GOOSE_", "SESSION_"))}
    # libpq does not expand a connection URI supplied through PGDATABASE.
    # Split it into environment fields rather than exposing it in psql argv.
    env.update(PGDATABASE="golang_core_test", PGHOST=url.hostname,
               PGPORT=str(url.port or 5432), PGCONNECT_TIMEOUT="3")
    if url.username is not None:
        env["PGUSER"] = urllib.parse.unquote(url.username)
    if "PGPASSWORD" in os.environ:
        env["PGPASSWORD"] = os.environ["PGPASSWORD"]
    if url.password is not None:
        env["PGPASSWORD"] = urllib.parse.unquote(url.password)
    for key, value in query:
        env[{"sslmode": "PGSSLMODE", "connect_timeout": "PGCONNECT_TIMEOUT"}[key]] = value

    def sql(statement):
        return run(["psql", "-X", "-w", "-qAt", "-v", "ON_ERROR_STOP=1"],
                   env, "SQL check", statement)

    schema = "core_smoke_" + secrets.token_hex(12)
    # The only interpolated SQL identifier is generated above, never user input.
    sql("CREATE SCHEMA " + schema)
    api = None
    try:
        env["PGOPTIONS"] = "-csearch_path=" + schema
        app_url = urllib.parse.urlunsplit(url._replace(
            query=urllib.parse.urlencode(query + [("search_path", schema)])))
        with socket.socket() as listener:
            listener.bind(("127.0.0.1", 0))
            port = listener.getsockname()[1]
        origin = "http://127.0.0.1:" + str(port)
        env.update(APP_ENV="test", HTTP_ADDR="127.0.0.1:" + str(port),
                   LOG_LEVEL="error", APP_ORIGIN=origin, DATABASE_URL=app_url,
                   SESSION_TTL="24h", SESSION_COOKIE_SECURE="false",
                   GOOSE_DRIVER="postgres", GOOSE_DBSTRING=app_url,
                   GOOSE_MIGRATION_DIR=str(ROOT / "migrations"))
        run(["goose", "-env=none", "up"], env, "Migration Up")
        require(sql("SELECT count(*) FROM goose_db_version "
                    "WHERE version_id=20261109000100 AND is_applied") == "1",
                "Migration version missing")
        # Compare applied versions with the ordered migration files, excluding
        # Goose's bookkeeping row with version 0.
        expected_versions = [str(int(path.name.split("_", 1)[0]))
                             for path in sorted((ROOT / "migrations").glob("*.sql"))]
        applied_versions_sql = ("SELECT version_id FROM goose_db_version "
                                "WHERE version_id > 0 AND is_applied ORDER BY version_id")
        require(sql(applied_versions_sql).splitlines() == expected_versions,
                "Applied migrations do not match ordered migration files after Up")
        require(sql("SELECT count(*) FROM goose_db_version "
                    "WHERE version_id=20261118000100 AND is_applied") == "1",
                "Taxonomy migration missing")
        require(sql("SELECT count(*) FROM goose_db_version "
                    "WHERE version_id=20261119000100 AND is_applied") == "1",
                "Content lifecycle migration missing")
        require(sql("SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() "
                    "AND tablename IN ('categories', 'tags', 'content_categories', 'content_tags')")
                == "4", "Taxonomy tables missing")
        versions_after_up = sql("SELECT count(*) FROM goose_db_version")
        # Reapplying must be harmless through Goose's migration tracking: the
        # second Up applies nothing, so no version row is added.
        run(["goose", "-env=none", "up"], env, "Repeated migration Up")
        require(sql("SELECT count(*) FROM goose_db_version") == versions_after_up
                and sql(applied_versions_sql).splitlines() == expected_versions,
                "Repeated Up applied something")
        print(f"PASS {len(expected_versions)} migrations on Up and nothing applied on repeated Up",
              flush=True)
        with tempfile.TemporaryDirectory(prefix="golang-core-smoke-") as output:
            binaries = Path(output)
            for name in ("api", "create-user", "cleanup-sessions", "permission-sync", "db-seed"):
                run(["go", "build", "-o", str(binaries / name), "./cmd/" + name],
                    env, "Build " + name)
            password = secrets.token_urlsafe(24)
            create_user(binaries / "create-user", env, password)
            require(sql("SELECT count(*) FROM users WHERE email='smoke@example.test'") == "1",
                    "CLI did not create the user")
            print("PASS build all CLIs and create-user with hidden password", flush=True)
            api = subprocess.Popen([str(binaries / "api")], env=env,
                                   stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            jar = http.cookiejar.CookieJar()
            client = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                        urllib.request.HTTPCookieProcessor(jar))

            # A second opener without cookies stands for an anonymous visitor.
            anonymous = urllib.request.build_opener(urllib.request.ProxyHandler({}))

            def request(path, method="GET", body=None, headers=None, status=200, opener=None):
                req = urllib.request.Request(origin + "/api/v1/" + path,
                    data=None if body is None else json.dumps(body).encode(),
                    headers=headers or {}, method=method)
                try:
                    response = (opener or client).open(req, timeout=3)
                except urllib.error.HTTPError as error:
                    response = error
                with response:
                    require(response.status == status, method + " " + path + " returned unexpected status")
                    require(response.headers.get("X-Request-ID"), "Missing request ID")
                    content = response.read()
                    return json.loads(content) if content else None

            deadline = time.monotonic() + 10
            while True:
                require(api.poll() is None, "API exited during startup")
                try:
                    require(request("health") == {"status": "ok"}, "Liveness failed")
                    break
                except urllib.error.URLError:
                    require(time.monotonic() < deadline, "API startup timed out")
                    time.sleep(0.1)
            require(request("ready") == {"status": "ready"}, "Readiness failed")
            request("auth/me", status=401)
            headers = {"Origin": origin, "Content-Type": "application/json"}
            credentials = {"email": "smoke@example.test", "password": password}
            login = request("auth/login", "POST", credentials, headers)["data"]
            require(any(cookie.name == "golang_core_session" for cookie in jar),
                    "Login did not issue a session cookie")
            me = request("auth/me")["data"]
            require(set(login) == {"user", "csrf_token"},
                    "Login response contract changed")
            require(me["user"] == login["user"]
                    and me["csrf_token"] == login["csrf_token"]
                    and me["user"]["email"] == credentials["email"],
                    "Authenticated user/CSRF token mismatch")
            require(isinstance(me.get("permissions"), list) and me["permissions"] == [],
                    "Authenticated user without roles must have an empty permissions array")
            request("auth/logout", "POST", headers={"Origin": origin}, status=403)
            request("auth/me")  # A rejected logout must not revoke the session.
            request("auth/logout", "POST", headers={"Origin": origin,
                    "X-CSRF-Token": me["csrf_token"]}, status=204)
            request("auth/me", status=401)
            request("roles", status=401)  # No session, so RBAC routes are closed too.
            require(sql("SELECT count(*) FROM sessions") == "0", "Logout did not revoke session")
            print("PASS health, ready, login, me, CSRF rejection and logout", flush=True)

            request("auth/login", "POST", credentials, headers)
            sql("UPDATE sessions SET created_at=now()-interval '2 hours', "
                "expires_at=now()-interval '1 hour'")
            request("auth/me", status=401)
            request("auth/login", "POST", credentials, headers)
            run([str(binaries / "cleanup-sessions")], env, "Cleanup CLI")
            require(sql("SELECT count(*) FROM sessions WHERE expires_at<=now()") == "0",
                    "Cleanup left expired sessions")
            require(sql("SELECT count(*) FROM sessions") == "1",
                    "Cleanup removed an active session")
            request("auth/me")
            print("PASS expired session rejection and cleanup preserving active session", flush=True)

            # RBAC journey: permission-sync registers the catalog and grants
            # developer to the smoke user, then the session may list roles.
            run([str(binaries / "permission-sync"), "-grant-developer", credentials["email"]],
                env, "Permission sync")
            roles = request("roles")["data"]
            require(isinstance(roles, list)
                    and {role.get("name") for role in roles} == {"developer"},
                    "GET roles did not return only developer")
            print("PASS permission-sync and GET /roles as developer, 401 without a session", flush=True)

            # Taxonomy journey with the developer session of the step above. The
            # cookie jar holds the current session; mutations need its CSRF token.
            permissions = request("permissions")["data"]
            expected_permissions = {
                "content.read", "content.create", "content.update", "content.delete",
                "content.publish", "roles.read", "roles.manage", "users.roles.read",
                "users.roles.manage", "users.read", "users.manage",
                "users.credentials.manage", "categories.read", "categories.create",
                "categories.update", "categories.delete", "categories.reorder",
                "tags.read", "tags.create", "tags.update", "tags.delete",
                "media.read", "media.upload", "media.update", "media.delete",
                "media.restore", "media.publish", "media_folders.read",
                "media_folders.create", "media_folders.update", "media_folders.delete",
            }
            require(isinstance(permissions, list)
                    and sorted(item.get("name", "") for item in permissions)
                    == sorted(expected_permissions),
                    "GET permissions did not return exactly the catalog permission names")
            write = {"Origin": origin, "Content-Type": "application/json",
                     "X-CSRF-Token": request("auth/me")["data"]["csrf_token"]}
            category = request("categories", "POST",
                               {"name": "Smoke category", "slug": "smoke-category"},
                               write, 201)["data"]
            tag = request("tags", "POST", {"name": "Smoke tag", "slug": "smoke-tag"},
                          write, 201)["data"]
            entry = request("contents", "POST",
                            {"title": "Smoke content", "slug": "smoke-content", "body": "smoke"},
                            write, 201)["data"]
            linked = request("contents/" + entry["id"] + "/categories", "PUT",
                             {"categories": [category["id"]]}, write)["data"]
            require([item["id"] for item in linked] == [category["id"]],
                    "PUT content categories did not return the linked category")
            linked = request("contents/" + entry["id"] + "/tags", "PUT",
                             {"tags": [tag["id"]]}, write)["data"]
            require([item["id"] for item in linked] == [tag["id"]],
                    "PUT content tags did not return the linked tag")
            listed = request("contents?category_id=" + category["id"] + "&tag_id=" + tag["id"]
                             )["data"]["items"]
            require([item["id"] for item in listed] == [entry["id"]],
                    "Content filter did not return exactly the linked content")
            print("PASS taxonomy: catalog permissions, category/tag/content create, links and filter",
                  flush=True)

            # Content lifecycle journey with the same developer session: create a
            # draft, publish it (CSRF and Origin as for every mutation), read it
            # through the public route without a cookie, unpublish it and read
            # the same URL again.
            nine = ["body", "created_at", "id", "published_at", "scheduled_at",
                    "slug", "status", "title", "updated_at"]
            five = ["body", "id", "published_at", "slug", "title"]
            lifecycle = request("contents", "POST",
                                {"title": "Smoke lifecycle", "slug": "smoke-lifecycle", "body": "lifecycle"},
                                write, 201)["data"]
            require(sorted(lifecycle) == nine and lifecycle["status"] == "draft",
                    "New content is not a draft with the nine fields")
            public_path = "public/contents/" + lifecycle["slug"]
            request(public_path, opener=anonymous, status=404)
            published = request("contents/" + lifecycle["id"] + "/publish", "POST",
                                headers=write)["data"]
            require(sorted(published) == nine and published["status"] == "published"
                    and published["published_at"] and published["scheduled_at"] is None,
                    "Publish did not return a published content")
            visible = request(public_path, opener=anonymous)["data"]
            require(sorted(visible) == five and visible["id"] == lifecycle["id"]
                    and visible["published_at"] == published["published_at"],
                    "Public route did not return the published content")
            unpublished = request("contents/" + lifecycle["id"] + "/unpublish", "POST",
                                  headers=write)["data"]
            require(unpublished["status"] == "draft" and unpublished["published_at"] is None,
                    "Unpublish did not return a draft")
            request(public_path, opener=anonymous, status=404)
            print("PASS lifecycle: draft, publish, public 200 without cookie, unpublish, public 404",
                  flush=True)
            api.terminate()
            require(api.wait(timeout=15) == 0, "API graceful shutdown failed")
            print("PASS SIGTERM graceful shutdown", flush=True)
    finally:
        if api is not None and api.poll() is None:
            api.terminate()
            try:
                api.wait(timeout=15)
            except subprocess.TimeoutExpired:
                api.kill()
                api.wait()
        env.pop("PGOPTIONS", None)
        sql("DROP SCHEMA " + schema + " CASCADE")


if __name__ == "__main__":
    try:
        smoke()
    except RuntimeError as error:
        # Only our own messages, never raw driver/process/HTTP exceptions.
        print("FAIL " + str(error), file=sys.stderr)
        sys.exit(1)
    except Exception:
        # Avoid raw exceptions/tracebacks that may embed URLs, cookies or tokens.
        print("FAIL smoke test (details hidden); check tools, dedicated test DB and application configuration",
              file=sys.stderr)
        sys.exit(1)
