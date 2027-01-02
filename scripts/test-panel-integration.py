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


def check_agent_exits(binary, tmp, env, base, api, admin, session):
    """Two independent panels. A real local agent posts a redacted route snapshot."""
    child = tmp / "child"
    child.mkdir()
    panel, sub = free_port(), free_port()
    url = f"http://127.0.0.1:{panel}/"
    child_env = dict(env, SUI_DB_FOLDER=str(child), SUI_BIN_FOLDER=str(child), SUI_API_PORT=str(panel),
                     SUI_CONTROL_SOCKET=str(child / "c.sock"), SUI_XRAY_CONFIG=str(child / "unused.json"))
    secret = secrets.token_hex(16)
    def cli(*args):
        subprocess.run([binary, *args], env=child_env, cwd=child, check=True, stdout=subprocess.DEVNULL)
    cli("setting", "-listen", "127.0.0.1", "-port", str(panel), "-subPort", str(sub))
    cli("admin", "-username", "test-child", "-password", secret)
    with sqlite3.connect(child / "s-ui.db") as db:
        db.execute("DELETE FROM settings WHERE key='subListen'")
        db.execute("INSERT INTO settings(key,value) VALUES ('subListen','127.0.0.1')")
    def local(path, **kwargs):
        return api(session, path, origin=url, **kwargs)
    with (child / "panel.log").open("wb") as log, subprocess.Popen([binary], cwd=child, env=child_env, stdout=log, stderr=log) as proc:
        try:
            for _ in range(150):
                try:
                    local("setup-status")
                    break
                except urllib.error.URLError:
                    time.sleep(.1)
            local("login", form={"user":"test-child","pass":secret})
            for _ in range(100):
                state = local("status?r=sbd,xry")
                if state["sbd"]["running"] and state["xry"]["running"]:
                    break
                time.sleep(.1)
            def mixed(tag):
                return local("inbounds/quick-add", body={"core_type":"sing-box", "protocol":"mixed", "tag":tag,
                    "count":1,"port":free_port(),"password":secret,"public_host":"127.0.0.1",
                    "advanced":{"listen":"127.0.0.1"}})["created"][0]
            front, exit_node = mixed("local-in"), mixed("local-exit")
            def save(obj, action, data):
                local("save", form={"object":obj,"action":action,"expected_revision":local("config")["revision"],"data":json.dumps(data)})
            settings = {"address":"127.0.0.1","port":exit_node["port"],"user":exit_node["client_name"],"pass":secret}
            save("outbounds","new",{"type":"xray","tag":"child-private","config":{"protocol":"socks","settings":settings}})
            config = local("config")["config"]
            config["route"] = {"rules":[{"action":"route","inbound":[front["tag"]],"outbound":"child-private"}]}
            save("config","set",config)
            # Persist the actual five presets plus a custom test URL without
            # sending a single public probe or enabling a background check.
            points = json.loads((Path(__file__).resolve().parents[1] / "backend/internal/ipecho/targets.json").read_text())
            points.append("https://example.org/health")
            for i, point in enumerate(points):
                local("proxy-monitors", body={"name":f"test-{i}", "type":"socks5", "host":"192.0.2.17",
                      "port":1080+i, "enabled":False, "interval":3600, "target":point})
            checks = local("proxy-monitors")
            assert {m["target"] for m in checks}=={"", *points[1:]} and all(not m["enabled"] for m in checks)
            print("PASS: five IP endpoints, default trace and custom URL persisted, disabled monitors")
            rev = local("config")["revision"]
            enrollment = api(admin, "agents", body={"name":"test-child","meta":{"region":"JP"}})
            path = "agents/" + str(enrollment["node"]["id"])
            agent_env = dict(child_env, SUI_AGENT_TOKEN=enrollment["token"], SUI_AGENT_PANEL=base)
            def heartbeat():
                subprocess.run([binary,"agent","-once"],cwd=child,env=agent_env,stdout=log,stderr=log,check=True,timeout=25)
                return api(admin,path)["report"]["panel"]["landings"]
            with socket.socket() as target:
                target.bind(("127.0.0.1",0))
                target.listen()
                target.settimeout(8)
                dest = "127.0.0.1:%d" % target.getsockname()[1]
                auth = base64.b64encode((front["client_name"] + ":" + secret).encode()).decode()
                with socket.create_connection(("127.0.0.1",front["port"]),timeout=8) as stream:
                    stream.sendall(f"CONNECT {dest} HTTP/1.1\r\nHost: {dest}\r\nProxy-Authorization: Basic {auth}\r\n\r\n".encode())
                    assert b" 200 " in stream.recv(8192)
                    stream.sendall(b"test")
                    with target.accept()[0] as accepted:
                        accepted.settimeout(8)
                        assert accepted.recv(4)==b"test"
                        report = heartbeat()
                        assert len(report["exits"])==1
                        row = report["exits"][0]
                        assert row["protocol"]=="socks5" and row["engine"]=="sing-box" and row["active"]==1 and row["bridge"]
                        assert all(v not in json.dumps(report) for v in (secret, "child-private", "127.0.0.1", settings["user"]))
            note = {"id":row["id"], "protocol":"socks5", "name":"Exit A", "region":"US"}
            api(admin,path,body={"landing":note},method="PATCH")
            assert heartbeat()["exits"][0].get("active",0)==0
            assert api(admin,path)["landing_notes"][str(row["id"])]==note
            old = api(admin,path)
            bill = dict(renewal_url="https://billing.example.org/servers",price=4.75,currency="USD",
                        billing_cycle=30,monthly_due_day=31,monthly_due_time="10:30",region="FR")
            patch = dict(before={k:old[k] for k in bill},billing=bill)
            result = api(admin,path+"/billing",method="PATCH",body=patch)
            assert result["region"]=="JP" and result["renewal_url"]==bill["renewal_url"] and result["next_due_at"]>0
            api(admin,path+"/billing",method="PATCH",body=patch,status=409)
            print("PASS: billing link saved, region unchanged, stale edit rejected")
            assert local("config")["revision"]==rev
            print("PASS: separate relay + controller, live native SOCKS5 heartbeat, privacy and region correction")
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=8)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()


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
    link_binary = os.environ.get("PANEL_TEST_ONECORE")
    if link_binary:
        link_binary = str(Path(link_binary).resolve())
        assert Path(link_binary).is_file()
        xray = True
        env.update(SUI_ENGINE="onecore", SUI_SKIP_CORE="false", SUI_XRAY_CONFIG=str(tmp / "unused.json"))
    elif xray:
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
    def api(s, path, form=None, body=None, status=200, origin=base, method=None):
        headers = {"X-Requested-With": "XMLHttpRequest"}
        data = urllib.parse.urlencode(form).encode() if form is not None else None
        if body is not None:
            data = json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
        req = urllib.request.Request(origin + "api/" + path, data, headers, method=method)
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
            api(a, "agents/timeline", status=401)
            api(a, "clients/refresh-links", body={}, status=401)
            api(a, "network-center/cores", status=401)
            api(a, "routing/preview", body={}, status=401)
            api(a, "routing/groups/1", status=401)
            api(a, "network-center/tsubasa", status=401)
            api(a, "network-center/tsubasa", body={"action":"share"}, status=401)
            api(a, "network-center/onecore", status=401)
            api(a, "network-center/onecore", body={"action":"create"}, status=401)
            api(a, "network-center/tuning", body={"action":"status","target":0}, status=401)
            grant_route = "network-center/tuning/access"
            api(a, grant_route, body={"action":"issue","target":0}, status=401)
            for s in (a, b):
                api(s, "login", {"user": "test-admin", "pass": secret})
            if api(a, "controller-mode")["can_enable"]:
                original = api(a, "controller-mode")["profile"]
                api(a, "controller-mode", body={"profile": "monitor"})
                history = api(a, "agents/timeline")
                assert history["end"] % 60 == 0 and history["points"] == []
                api(a, "controller-mode", body={"profile": original})
                print("PASS: authenticated fleet timeline and empty monitor profile")
            path = "network-center/tsubasa"
            status = api(a, path)
            assert status["peers"] == [] and not status["enabled"]
            status = api(a, path, body=dict(action="save", revision=status["revision"],
                         server=dict(status["server"], host="127.0.0.1", count=3)))
            status = api(a, path, body=dict(action="add", revision=status["revision"], name="test-device"))
            peer = status["peers"][0]
            assert peer["ip"] == "10.9.0.2" and "password" not in peer
            assert "tsubasa.server.v1" not in api(b, "settings?snapshot=1")["settings"]
            share = api(a, path, body=dict(action="share", revision=status["revision"], id=peer["id"]))
            assert share["uri"].startswith("tsubasa://") and "127.0.0.1:15300" in share["client_config"]
            export = api(a, path, body=dict(action="export", revision=status["revision"]))
            assert "15300-15302" in export["server_config"] and peer["ip"] in export["peers_config"]
            print("PASS: authenticated Tsubasa profiles, masked status and separate credentials")
            # Isolated test instance only. Never ask the host to change firewall rules.
            center = api(a, "network-center")
            assert center["cloudflare"][0]["kind"]=="panel" and center["cloudflare"][0]["listen_port"]==panel
            tuning=api(a, "network-center/tuning", body={"target":0,"action":"status"})
            assert tuning["mode"]=="off" and not tuning.get("token")
            # Exercise both authentication boundaries without writing any host setting.
            key = api(a, "monitor-key", body={})["key"]
            def desktop_request(action, status=200, code=""):
                headers = {"Content-Type":"application/json","X-Monitor-Key":key}
                if code:
                    headers["X-Desktop-Tuning"] = code
                payload = json.dumps(dict(target=0, action=action, profile="bbr",mode="once")).encode()
                req = urllib.request.Request(base+"apiv2/monitor/tuning",payload,headers)
                try:
                    result = session().open(req,timeout=8)
                except urllib.error.HTTPError as exc:
                    result = exc
                with result:
                    assert result.status==status, (action,result.status)
                    return json.load(result)
            assert desktop_request("status")["success"]
            assert not desktop_request("preview",403)["success"]
            grant = api(a,grant_route,body={"action":"issue","target":0})
            assert grant["code"].startswith("1sui-tune:") and 0<grant["expires_at"]-time.time()<=901
            assert "code" not in api(b,grant_route,body={"action":"status","target":0})
            if tuning["supported"]:
                assert desktop_request("preview",code=grant["code"])["obj"]["token"]
            api(a,grant_route,body={"action":"revoke","target":0})
            assert not desktop_request("preview",403,grant["code"])["success"]
            api(a,"monitor-key/delete",body={})
            print("PASS: desktop read-only status, separate admin grant, no redisclosure and revocation")
            report=api(a, "network-center/cores")
            assert report["sing_box"]["checked"]=="valid"
            if xray:
                assert report["xray"]["checked"]=="valid"
            if link_binary:
                assert report["integrated"] and center["onecore"]
            print("PASS: authenticated core check, loopback origin and read-only tuning status")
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
            assert snap["settings"]["updateSource"] == "stable"
            for source in ("branch:release/preview", "preview", "stable"):
                api(a, "save", {"object":"settings","action":"set","expected_revision":snap["revision"],
                                "data":json.dumps({"updateSource":source})})
                snap = api(b,"settings?snapshot=1")
                assert snap["settings"]["updateSource"] == source == api(b,"version?view=status")["source"]
            print("PASS: branch, preview and stable source shared by both sessions without downloading updates")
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
            refreshed = api(a, "clients/refresh-links", body={"id": node["client_id"]})
            assert not refreshed.get("skipped")
            assert api(a, "clients/refresh-links", body={}) == {"updated": 0}
            print("PASS: authenticated per-user refresh and idempotent full refresh")
            snapshot = api(a, "load")
            # Embedded Xray is the default even when the optional 1s-link client isn't under test.
            shared = bool(link_binary) or (center["onecore"] and not xray)
            assert report.get("integrated", False) == shared
            assert snapshot["routing"] == {"xray": [], "exits": [], "shared": shared}
            verdict = api(a, "routing/preview", body=dict(core="sing-box", revision=snapshot["revision"],
                          sample=dict(inbound=saved["tag"], network="tcp", destination="docs.example.org", port=443),
                          route={"rules": [{"action": "sniff"}, {"domain_suffix": ["example.org"], "action": "reject"}]}))
            assert (verdict["state"], verdict["number"], verdict["action"]) == ("hit", 2, "reject")
            assert api(a, "load")["revision"] == snapshot["revision"]
            print("PASS: authenticated read-only draft routing preview")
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
                    if link_binary:
                        assert not (tmp / "unused.json").exists()
                        for carrier, (_, inbound) in zip(("tls", "quic", "wss", "auto"), endpoints * 2):
                            client_port, outer_port = free_port(), free_port()
                            while client_port == outer_port: client_port = free_port()
                            def state(): return api(a, "network-center/onecore")
                            def change(action, **kwargs):
                                return api(a, "network-center/onecore", body=dict(action=action, entry=inbound["id"],
                                    revision=state()["revision"], **kwargs))
                            options = dict(bind="127.0.0.1", port=outer_port, host="127.0.0.1",max_sessions=16,
                                            client_port=client_port, network="tcp", carrier=carrier, compression="auto", padding=128, padding_mode="random")
                            paired = change("create", **options)
                            current = paired["links"][0]
                            for _ in range(30):
                                if current["target_state"] != "changing": break
                                time.sleep(.1)
                                current = state()["links"][0]
                            assert current["target_state"] == "online" and current["max_sessions"] == 16, current["target_state"]
                            assert paired["integrated"] and paired["links"][0]["state"]=="running"
                            private = paired["client"]["links"][0]["identity"]["private_key_pem"]
                            assert private and "private_key_pem" not in json.dumps(state())
                            assert "onecore.links.v1" not in json.dumps(api(b, "settings?snapshot=1"))
                            with sqlite3.connect(tmp / "s-ui.db") as db:
                                assert private not in db.execute("SELECT value FROM settings WHERE key='onecore.links.v1'").fetchone()[0].replace("\\n", "\n")
                                assert not db.execute("SELECT count(*) FROM changes WHERE key='onecore' AND obj LIKE '%private_key%'").fetchone()[0]
                            path=tmp / "client.json"
                            with os.fdopen(os.open(path, os.O_CREAT | os.O_TRUNC | os.O_WRONLY, 0o600), "w") as f:
                                json.dump(paired["client"], f)
                            probe = [link_binary, "probe", "-c", str(path)]
                            used = "quic" if carrier == "auto" else carrier
                            assert json.loads(subprocess.check_output(probe, timeout=12))["carrier"] == used
                            checked = state()["links"][0]["stats"]
                            assert checked["probes"] == 1 and checked["tx"]["plain"] == 0
                            worker = subprocess.Popen([link_binary, "run", "-c", str(path)], cwd=tmp, env=env, stdout=subprocess.PIPE)
                            try:
                                assert b"ready" in worker.stdout.readline()
                                auth = base64.b64encode((inbound["client_name"] + ":" + secret).encode()).decode()
                                with contextlib.closing(http.client.HTTPConnection("127.0.0.1", client_port, timeout=8)) as conn:
                                    conn.request("GET", f"http://127.0.0.1:{target.server_port}/test", headers={"Proxy-Authorization":"Basic "+auth})
                                    resp=conn.getresponse()
                                    assert resp.status==200 and resp.read()==nonce
                                metrics = state()["links"][0]["stats"]
                                assert metrics["tx"]["plain"]>0 and metrics["last_data"]>0 and metrics[used]>0
                                assert metrics["tx"]["s2"]+metrics["tx"]["zstd"] == metrics["tx"]["compressed"]
                            finally:
                                worker.terminate()
                                worker.wait(timeout=10)
                            assert change("pause")["links"][0]["state"]=="paused"
                            assert change("resume")["links"][0]["state"]=="running"
                            if carrier == "auto":
                                rotated = change("replace",confirm=True,**options)
                                assert rotated["client"]["links"][0]["identity"]["private_key_pem"] != private
                                assert subprocess.run(probe, timeout=12, capture_output=True).returncode != 0
                                path.write_text(json.dumps(rotated["client"]))
                                assert json.loads(subprocess.check_output(probe, timeout=12))["carrier"]=="quic"
                                assert "private_key_pem" not in json.dumps(state())
                            assert not change("delete")["links"]
                            print("PASS: one-process paired",carrier,"traffic, key isolation and lifecycle")
                    if xray:
                        role = api(a, "controller-mode", body={"profile": "full"})
                        assert role["profile"] == "full" and role["can_control"] and role["can_enable"]
                        assert not role["lite"] and not role["singbox_only"]
                        assert role["min_cpu_cores"] == 1 and role["min_memory_bytes"] == 512 << 20
                        if os.environ.get("PANEL_TEST_1C_512M") == "1":
                            assert (role["cpu_cores"], role["memory_bytes"]) == (1, 512 << 20), role
                            print("PASS: full control on 1 CPU and 512 MiB")
                        if link_binary:
                            # Exercise rolling upgrades with an older panel and its matching agent.
                            child_binary = Path(os.environ.get("PANEL_TEST_CHILD", binary)).resolve(strict=True)
                            check_agent_exits(child_binary, tmp, env, base, api, a, session())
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
