"""Exercise the included Linux release binaries against an isolated PostgreSQL.
Run from the repository root with PG_BINDIR pointing at a local installation.
No test credentials or connection strings are printed or persisted.
"""
import getpass
import json
import os
from pathlib import Path
import signal
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request


def port():
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


def run():
    pg = Path(os.environ["PG_BINDIR"])
    root = Path.cwd()
    checks = []
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        subprocess.run([pg / "initdb", "-D", work / "data", "-A", "trust"],
                       check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        pg_port, public_port, management_port = port(), port(), port()
        dsn = f"postgres://{getpass.getuser()}@127.0.0.1:{pg_port}/postgres?sslmode=disable"
        pg_log = (work / "postgres.log").open("w")
        server = subprocess.Popen([
            pg / "postgres", "-D", work / "data", "-h", "127.0.0.1", "-p", str(pg_port),
            "-c", "unix_socket_directories=", "-c", "log_min_error_statement=panic",
            "-c", "log_parameter_max_length=0", "-c", "log_parameter_max_length_on_error=0",
        ], stdout=pg_log, stderr=pg_log)
        gateway = None
        try:
            for _ in range(100):
                ready = subprocess.run([pg / "pg_isready", "-h", "127.0.0.1", "-p", str(pg_port), "-q"])
                if ready.returncode == 0:
                    break
                time.sleep(0.05)
            else:
                raise RuntimeError("temporary PostgreSQL startup failed")
            env = os.environ | {"GATEWAY_MIGRATION_DATABASE_URL": dsn}
            subprocess.run([root / "bin/migrate-linux-amd64", "up"], env=env, check=True)
            checks.append("migration_binary_up")
            subprocess.run([
                pg / "psql", dsn, "-v", "ON_ERROR_STOP=1", "-c",
                "CREATE ROLE smoke_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB; "
                "GRANT hgw_app TO smoke_app; "
                "CREATE ROLE smoke_boot LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB; "
                "GRANT hgw_identity_bootstrap TO smoke_boot;",
            ], check=True, stdout=subprocess.DEVNULL)
            boot_dsn = dsn.replace(getpass.getuser() + "@", "smoke_boot@")
            env = os.environ | {"GATEWAY_BOOTSTRAP_DATABASE_URL": boot_dsn}
            issued = subprocess.run([root / "bin/identity-bootstrap-linux-amd64", "Smoke tenant"],
                                    env=env, check=True, stdout=subprocess.PIPE, text=True)
            token = json.loads(issued.stdout)["secret"]
            checks.append("bootstrap_binary_issuance")
            app_dsn = dsn.replace(getpass.getuser() + "@", "smoke_app@")
            env = os.environ | {
                "GATEWAY_MODE": "fixture", "GATEWAY_IDENTITY_DATABASE_URL": app_dsn,
                "GATEWAY_IDENTITY_LOCAL_ADMIN": "true", "GATEWAY_ADDR": f"127.0.0.1:{public_port}",
                "GATEWAY_MANAGEMENT_ADDR": f"127.0.0.1:{management_port}",
            }
            gateway_log = (work / "gateway.log").open("w")
            gateway = subprocess.Popen([root / "bin/gateway-linux-amd64"], env=env,
                                       stdout=gateway_log, stderr=gateway_log)

            def request(method, path, auth=None, body=None, public=False):
                selected = public_port if public else management_port
                headers = {"Content-Type": "application/json"}
                if auth:
                    headers["Authorization"] = "Bearer " + auth
                payload = None if body is None else json.dumps(body).encode()
                req = urllib.request.Request(f"http://127.0.0.1:{selected}{path}", payload, headers, method=method)
                try:
                    with urllib.request.urlopen(req, timeout=2) as response:
                        return response.status, response.read()
                except urllib.error.HTTPError as error:
                    return error.code, error.read()

            for _ in range(100):
                try:
                    if request("GET", "/readyz")[0] == 200:
                        break
                except (OSError, urllib.error.URLError):
                    time.sleep(0.05)
            else:
                raise RuntimeError("gateway binary startup failed")
            assert request("GET", "/admin/v1/tenant")[0] == 401
            assert request("GET", "/admin/v1/tenant", token)[0] == 200
            assert request("POST", "/admin/v1/projects", token, {"name": "Smoke project"})[0] == 201
            checks.append("private_management_auth_and_project")
            status, raw = request("POST", "/admin/v1/api-keys", token, {"scopes": ["identity:read"]})
            assert status == 201
            leaf = json.loads(raw)
            assert request("POST", "/v1/chat/completions", leaf["secret"], {}, public=True)[0] == 403
            status, raw = request("GET", "/admin/v1/api-keys", token)
            assert status == 200 and token.encode() not in raw and leaf["secret"].encode() not in raw
            checks.append("scope_enforcement_and_credential_redaction")
            status, raw = request("POST", f"/admin/v1/api-keys/{leaf['key']['id']}/rotate", token)
            assert status == 201
            rotated = json.loads(raw)
            assert request("GET", "/admin/v1/tenant", leaf["secret"])[0] == 401
            assert request("DELETE", f"/admin/v1/api-keys/{rotated['key']['id']}", token)[0] == 204
            assert request("GET", "/admin/v1/tenant", rotated["secret"])[0] == 401
            checks.append("binary_key_rotation_revocation")
            gateway.send_signal(signal.SIGTERM)
            assert gateway.wait(timeout=5) == 0
            gateway_log.close()
            logs = (work / "gateway.log").read_text()
            assert all(secret not in logs for secret in [token, leaf["secret"], rotated["secret"]])
            checks.append("graceful_shutdown_and_log_redaction")
            env = os.environ | {"GATEWAY_MIGRATION_DATABASE_URL": dsn}
            subprocess.run([root / "bin/migrate-linux-amd64", "down"], env=env, check=True)
            checks.append("migration_binary_down")
        finally:
            if gateway is not None and gateway.poll() is None:
                gateway.terminate()
                gateway.wait(timeout=5)
            server.terminate()
            server.wait(timeout=5)
            pg_log.close()
    print(json.dumps({"exit_code": 0, "checks": checks}, indent=2))


if __name__ == "__main__":
    run()
