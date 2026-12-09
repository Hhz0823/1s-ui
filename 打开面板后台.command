#!/usr/bin/env python3
"""Open this server's admin panel through authenticated SSH on macOS."""
import base64
import hashlib
import json
import os
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent
LOCAL_PORT = 22095
PANEL = f"http://127.0.0.1:{LOCAL_PORT}/app/"


def config():
    path = ROOT / ".env"
    if path.stat().st_mode & 0o077 or path.stat().st_uid != os.getuid():
        raise ValueError("请确认 .env 由当前用户持有，权限为 600。")
    result = {}
    for line in path.read_text().splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, value = line.split("=", 1)
        value = value.strip()
        if len(value) >= 2 and value[0] == value[-1] and value[0] in ("'", '"'):
            value = value[1:-1]
        result[key.strip()] = value
    return result


def main():
    cfg = config()
    if os.environ.get("SUI_LAUNCHER_ASKPASS") == "1":
        print(cfg.get("SSH_PASSWORD", ""))
        return
    host, user = cfg["SSH_HOST"], cfg["SSH_USER"]
    port = int(cfg.get("SSH_PORT") or "22")
    if not re.fullmatch(r"[A-Za-z0-9.:%_-]+", host) or host.startswith("-") or not re.fullmatch(r"[A-Za-z0-9._-]+", user) or not 0 < port < 65536:
        raise ValueError("请检查 SSH 主机、端口和用户。")
    home = Path.home() / "Library/Caches/1s-ui-ssh"
    home.mkdir(mode=0o700, parents=True, exist_ok=True)
    if home.is_symlink() or home.stat().st_uid != os.getuid() or home.stat().st_mode & 0o077:
        raise ValueError("SSH 连接缓存目录必须仅当前用户可访问。")
    ctl = home / hashlib.sha256(f"{user}@{host}:{port}:{LOCAL_PORT}".encode()).hexdigest()[:16]
    ssh = ["/usr/bin/ssh", "-F", "/dev/null", "-S", str(ctl), "-p", str(port), "-l", user,
           "-o", "StrictHostKeyChecking=yes", "-o", "ConnectTimeout=12", "-o", "ServerAliveInterval=30",
           "-o", "ServerAliveCountMax=3", "-o", "NumberOfPasswordPrompts=1", "-o", "ExitOnForwardFailure=yes"]
    if cfg.get("SSH_KEY_PATH"):
        ssh += ["-i", str(Path(cfg["SSH_KEY_PATH"]).expanduser()), "-o", "IdentitiesOnly=yes"]
    env = {**os.environ, "SSH_ASKPASS": str(Path(__file__).resolve()), "SSH_ASKPASS_REQUIRE": "force",
           "DISPLAY": os.environ.get("DISPLAY") or "1", "SUI_LAUNCHER_ASKPASS": "1"}
    if subprocess.run(ssh + ["-O", "check", "--", host], capture_output=True).returncode:
        subprocess.run(ssh + ["-M", "-o", "ControlPersist=30m", "-fN", "-L",
                              f"127.0.0.1:{LOCAL_PORT}:127.0.0.1:2095", "--", host],
                       env=env, stdin=subprocess.DEVNULL, check=True)
    request = {"id": "ssh-login", "method": "panel.access", "payload": base64.b64encode(b'{"actor":"ssh-admin"}').decode()}
    result = subprocess.run(ssh + ["-o", "BatchMode=yes", "--", host,
                            "curl -fsS --max-time 10 --unix-socket /run/s-ui/control.sock -H 'Content-Type: application/json' --data-binary @- http://local/v1/rpc"],
                            input=json.dumps(request), capture_output=True, text=True, check=True)
    reply = json.loads(result.stdout)
    grant = json.loads(base64.b64decode(reply["payload"], validate=True)) if reply.get("ok") else {}
    token = grant.get("token", "")
    if not reply.get("ok") or not re.fullmatch(r"[A-Za-z0-9_-]{43}", token):
        raise ValueError("面板未签发一次性登录凭证，请检查服务及 SSH 用户的控制套接字权限。")
    subprocess.run(["/usr/bin/open", PANEL + "login#ssh-grant=" + token], check=True)
    print(f"已通过 SSH 打开面板。当前浏览器会话入口为 {PANEL}")


if __name__ == "__main__":
    try:
        main()
    except (OSError, KeyError, ValueError, subprocess.SubprocessError) as err:
        # Never include a grant-bearing URL, subprocess output or credentials in diagnostics.
        print(f"打开面板失败（{type(err).__name__}）。请检查 .env、已信任的 SSH 主机密钥、网络及本机 22095 端口。", file=sys.stderr)
        sys.exit(1)
