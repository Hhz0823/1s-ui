"""Run the built panel against a temporary database. Usage: python3 scripts/test-panel-integration.py SUI DIST"""
import base64
import contextlib
import http.client
import http.cookiejar
import http.server
import json
import os
import secrets
import socket
import sqlite3
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path


def free_port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def run(binary, dist, tmp):
    # Use separate ports for all services and never inherit a production SUI_* override.
    ports = set()
    while len(ports) < 4:
        ports.add(free_port())
    panel, sub, proxy, xport = ports
    env = {k: v for k, v in os.environ.items() if not k.startswith("SUI_")}
    env.update(SUI_DB_FOLDER=str(tmp), SUI_CONTROL_SOCKET=str(tmp / "control.sock"),
               SUI_FRONTEND_DIR=str(dist), SUI_API_LISTEN="127.0.0.1", SUI_API_PORT=str(panel), SUI_SKIP_CORE="true")
    hy = os.environ.get("PANEL_TEST_HYSTERIA")
    if hy:
        env["SUI_HYSTERIA_PATH"] = str(Path(hy).resolve())
    xray = os.environ.get("PANEL_TEST_XRAY")
    if xray:
        env.update(SUI_XRAY_PATH=str(Path(xray).resolve()), SUI_XRAY_CONFIG=str(tmp / "xray.json"), SUI_SKIP_CORE="false")
    secret = secrets.token_hex(16)
    def cli(*args):
        subprocess.run([binary, *args], env=env, cwd=tmp, check=True, stdout=subprocess.DEVNULL)
    cli("setting", "-listen", "127.0.0.1", "-port", str(panel), "-subPort", str(sub))
    cli("admin", "-username", "test-admin", "-password", secret)
    with sqlite3.connect(tmp / "s-ui.db") as db:
        db.execute("DELETE FROM settings WHERE key='subListen'")
        db.execute("INSERT INTO settings(key,value) VALUES ('subListen','127.0.0.1')")
    base = f"http://127.0.0.1:{panel}/"
    def session():
        return urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
    def api(s, path, form=None, body=None, status=200):
        headers = {"X-Requested-With": "XMLHttpRequest"}
        data = urllib.parse.urlencode(form).encode() if form is not None else None
        if body is not None:
            data = json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
        req = urllib.request.Request(base + "api/" + path, data, headers)
        try:
            resp = s.open(req, timeout=5)
        except urllib.error.HTTPError as exc:
            resp = exc
        with resp:
            result = json.load(resp)
            assert resp.status == status and result["success"] == (status == 200), (path, resp.status, result.get("msg"))
            return result["obj"]
    a, b = session(), session()
    with open(tmp / "panel.log", "wb") as log, subprocess.Popen([binary], cwd=tmp, env=env, stdout=log, stderr=log) as proc:
        try:
            for _ in range(100):
                try:
                    with a.open(base + "app/login", timeout=1) as page:
                        assert b'<div id="app">' in page.read()
                    break
                except urllib.error.URLError:
                    if proc.poll() is not None:
                        raise RuntimeError("test panel exited before startup")
                    time.sleep(.1)
            else:
                raise RuntimeError("test panel did not start")
            for s in (a, b):
                api(s, "login", {"user": "test-admin", "pass": secret})
            # Isolated test instance only. Never ask the host to change firewall rules.
            center = api(a, "network-center")
            initial = center["guard"]
            assert not initial["policy"]["web_rps"] and not initial["policy"]["udp_ports"]
            assert not api(a, "network-center/live")["options"]["lan"]
            policy = dict(web_rps=200, udp_ports=[], per_source=0, total=0)
            preview = api(a, "network-center/node", body=dict(target=0, action="preview", policy=policy))
            assert preview["policy"] == initial["policy"]
            applied = api(a, "network-center/node", body=dict(target=0, action="apply", policy=policy, revision=preview["revision"]))
            assert api(b, "network-center")["guard"]["policy"]["web_rps"] == 200
            api(b, "network-center/node", body=dict(target=0, action="apply", policy=initial["policy"], revision=applied["revision"]))
            assert api(a, "network-center")["guard"]["policy"] == initial["policy"]
            print("PASS: network protection preview, apply and restore")
            if xray:
                for _ in range(60):
                    status = api(a, "status?r=sbd,xry")
                    if status["sbd"]["running"] and status["xry"]["running"]: break
                    time.sleep(.2)
                assert status["sbd"]["running"] and status["xry"]["running"] and not status["xry"]["has_inbounds"]
                assert not status["xry"]["exclusive_run"] and not status["xry"].get("on_demand"), status["xry"]
            x, y = api(a, "config"), api(b, "config")
            graph = api(a, "topology")
            assert "local" in graph["nodes"] and graph["edges"] == graph["paths"] == []
            overlay = graph["overlay"]
            overlay["items"] = [dict(id="manual:local→external:lab", level="strong",
                                     to="external:lab", note="lab", hidden=True, **{"from": "local"})]
            saved = api(a, "topology/overlay", body=overlay)
            assert api(b, "topology")["overlay"] == saved and saved["items"] == overlay["items"]
            assert api(b, "config")["revision"] == y["revision"]
            print("PASS: topology annotations persist independently of proxy configuration")
            def save(s, snap, status=200):
                # Status becomes visible while the real Xray process is still in its startup grace period.
                for attempt in range(30):
                    try:
                        return api(s, "save", {"object": "config", "action": "set", "expected_revision": snap["revision"],
                                               "data": json.dumps(snap["config"])}, status=status)
                    except AssertionError as err:
                        if not xray or "core operation already in progress" not in str(err) or attempt == 29: raise
                        time.sleep(.2)
            x["config"]["log"]["level"] = "warn"
            assert save(a, x)["saved"]
            y["config"]["log"]["timestamp"] = True
            assert save(b, y, 409)["conflict"]
            assert api(b, "config")["config"]["log"]["level"] == "warn"
            api(a, "save", {"object": "config", "action": "set", "data": "{}"}, status=400)
            snap = api(a, "settings?snapshot=1")
            assert snap["settings"]["nodeCore.hysteria2"] == "hysteria2"
            ack = api(a, "save", {"object": "settings", "action": "set", "expected_revision": snap["revision"],
                                  "data": json.dumps({"nodeCore.vmess": "xray"})})
            assert ack["saved"] and ack["settings"]["nodeCore.vmess"] == "xray"
            assert api(b, "load")["nodeCores"]["vmess"] == "xray"
            assert api(b, "settings?snapshot=1")["settings"]["nodeCore.vmess"] == "xray"
            print("PASS: protocol core preferences persist across administrator sessions")
            # An unwritable marker after commit is a saved change with an actionable warning.
            (tmp / ".frontend_apply_required").mkdir(exist_ok=True)
            snap = api(a, "settings?snapshot=1")
            ack = api(a, "save", {"object": "settings", "action": "set", "expected_revision": snap["revision"],
                                  "data": json.dumps({"webPort": str(panel)})})
            assert ack["saved"] and ack["apply_error"] and ack["revision"] > snap["revision"], ack.keys()
            (tmp / ".frontend_apply_required").rmdir()
            node = api(a, "inbounds/quick-add", body={"core_type": "sing-box", "protocol": "mixed", "tag": "local-test",
                       "count": 1, "port": proxy, "password": secret, "public_host": "127.0.0.1",
                       "advanced": {"listen": "127.0.0.1", "tcp_keep_alive": "45s"}})["created"][0]
            saved = api(a, "inbounds?id=" + str(node["id"]))["inbounds"][0]
            assert (saved["listen"], saved["tcp_keep_alive"]) == ("127.0.0.1", "45s")
            api(a, "restartSb", {})
            if hy:
                with socket.socket(type=socket.SOCK_DGRAM) as udp:
                    udp.bind(("127.0.0.1", 0))
                    hyport = udp.getsockname()[1]
                item = api(a, "inbounds/quick-add", body={"protocol": "hysteria2", "count": 1, "port": hyport,
                           "public_host": "127.0.0.1", "advanced": {"listen": "127.0.0.1", "bbr_profile": "standard"}})["created"][0]
                assert item["link"].startswith("hysteria2://")
                assert api(a, "status?r=xry")["hy2"]["active"] == 1
                assert api(a, "inbounds?id=" + str(item["id"]))["inbounds"][0]["core_type"] == "hysteria2"
                print("PASS: official Hysteria 2 quick add, share link and process health")
            inventory = api(a, "network-center/node", body=dict(target=0, action="inventory"))
            assert any(r.get("tag") == saved["tag"] and r["port"] == proxy and
                       r["protocol"] == "mixed" and r["evidence"] == "listening" for r in inventory)
            assert secret not in json.dumps(inventory)
            print("PASS: local proxy inventory matched the mixed listener without exposing credentials")
            endpoints = [(proxy, node)]
            if xray:
                xnode = api(a, "inbounds/quick-add", body={"core_type": "xray", "protocol": "http", "tag": "test-xray",
                            "count": 1, "port": xport, "password": secret, "public_host": "127.0.0.1",
                            "advanced": {"listen": "127.0.0.1"}})["created"][0]
                endpoints.append((xport, xnode))
            nonce = secrets.token_bytes(24)
            class Target(http.server.BaseHTTPRequestHandler):
                def do_GET(self):
                    self.send_response(200)
                    self.end_headers()
                    self.wfile.write(nonce)
                def log_message(self, *_):
                    pass
            with http.server.HTTPServer(("127.0.0.1", 0), Target) as target:
                threading.Thread(target=target.serve_forever, daemon=True).start()
                try:
                    for port, inbound in endpoints:
                        creds = base64.b64encode((inbound["client_name"] + ":" + secret).encode()).decode()
                        with contextlib.closing(http.client.HTTPConnection("127.0.0.1", port, timeout=5)) as conn:
                            conn.request("GET", f"http://127.0.0.1:{target.server_port}/test", headers={"Proxy-Authorization": "Basic " + creds})
                            resp = conn.getresponse()
                            assert resp.status == 200 and resp.read() == nonce
                    if xray:
                        role = api(a, "controller-mode", body={"profile": "full"})
                        assert role["profile"] == "full" and role["can_control"] and role["can_enable"]
                        assert not role["lite"] and not role["singbox_only"]
                        assert role["min_cpu_cores"] == 1 and role["min_memory_bytes"] == 512 << 20
                        if os.environ.get("PANEL_TEST_1C_512M") == "1":
                            assert (role["cpu_cores"], role["memory_bytes"]) == (1, 512 << 20), role
                            print("PASS: full control on 1 CPU and 512 MiB")
                        snapshot = api(a, "settings?snapshot=1")
                        api(a, "save", {"object": "outbounds", "action": "new", "expected_revision": snapshot["revision"],
                                        "data": json.dumps({"type": "socks", "tag": "test-fixed-exit", "server": "127.0.0.1", "server_port": 1})})
                        state = api(a, "sdwan")
                        assert state["can_control"]
                        exit_id = next(e["id"] for e in state["landing_exits"] if e["tag"] == "test-fixed-exit")
                        cfg = dict(state["settings"], enabled=True, relay_limit=1,
                                   landings=[{"inbound_id": node["id"], "outbound_id": exit_id}])
                        updated = api(a, "sdwan/settings", body=cfg)
                        assert updated["settings"]["landings"] == cfg["landings"]
                        creds = base64.b64encode((node["client_name"] + ":" + secret).encode()).decode()
                        with contextlib.closing(http.client.HTTPConnection("127.0.0.1", proxy, timeout=5)) as conn:
                            try:
                                conn.request("GET", f"http://127.0.0.1:{target.server_port}/test", headers={"Proxy-Authorization": "Basic " + creds})
                                resp = conn.getresponse()
                                assert resp.status >= 400 and nonce not in resp.read(), "pinned entry leaked to direct"
                            except (ConnectionResetError, http.client.RemoteDisconnected):
                                pass
                        print("PASS: bound subscription with no relays cannot reach the target directly")
                finally:
                    target.shutdown()
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=8)
            except subprocess.TimeoutExpired:
                proc.kill()
    if xray: print("PASS: idle Xray on startup, concurrent sing-box and Xray authenticated traffic")
    print("PASS: protected saves, post-commit warning, advanced Mixed node and authenticated loopback traffic")


if __name__ == "__main__":
    binary, dist = map(lambda p: Path(p).resolve(), sys.argv[1:])
    assert sum(p.read_text().count("--ui-accent:") for p in (dist / "assets").glob("*.css")) == 1, "duplicated/missing global theme"
    with tempfile.TemporaryDirectory(prefix="panel-ci-") as tmp:
        run(binary, dist, Path(tmp))
