#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
nptunnel 服务端一键部署脚本（SSH 密码认证部署到远程 Linux，供测试使用）

流程：
  1. 本地交叉编译 Linux 服务端二进制 nptunnel-server（GOOS=linux）
  2. 通过 SSH（IP/用户名/密码）连接远程主机
  3. SFTP 上传二进制与 server.toml 配置（TOML 格式）
  4. root + systemd 环境 -> 安装为 systemd 服务并启动
     其它环境（非 root / 无 systemd）-> nohup 后台启动
  5. 校验进程与监听端口，输出部署摘要（含 token）

配置方式：读取当前目录（或脚本所在目录 scripts/）的 .env 文件，
  模板见 scripts/.env.example；已设置的环境变量优先级高于 .env。
  缺失的必填项（host/user/password）会在运行时交互输入。
  交叉编译的服务端二进制会保留在仓库根目录的 dist/ 下。

依赖：Python 3.8+，pip install paramiko
"""

import getpass
import os
import secrets
import subprocess
import sys
import tempfile
import time

try:
    import paramiko
except ImportError:
    sys.exit("缺少依赖 paramiko，请先安装：pip install paramiko")

try:
    sys.stdout.reconfigure(encoding="utf-8")  # Windows 下避免 GBK 输出乱码
except Exception:
    pass

def log(msg):
    print(msg, flush=True)


# 仓库根目录与编译产物目录（dist/）：本脚本位于 scripts/ 下，根目录在其上一级
REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
DIST_DIR = os.path.join(REPO_ROOT, "dist")


def to_toml_value(v):
    """把 Python 标量转为 TOML 字面量（字符串 / 整数 / 布尔）。"""
    if isinstance(v, bool):
        return "true" if v else "false"
    if isinstance(v, int):
        return str(v)
    return '"%s"' % str(v).replace("\\", "\\\\").replace('"', '\\"')


def write_toml(path, cfg):
    """把扁平配置 dict 写成 TOML（服务端配置无嵌套表，足够使用）。"""
    with open(path, "w", encoding="utf-8") as f:
        for k, v in cfg.items():
            f.write(f"{k} = {to_toml_value(v)}\n")


def parse_toml_flat(text):
    """解析扁平 TOML（仅 key = value，含 # 注释），返回 dict。"""
    cfg = {}
    for line in text.splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, _, val = line.partition("=")
        key, val = key.strip(), val.strip()
        if val.startswith('"'):
            cfg[key] = val.strip('"')
        elif val.lower() in ("true", "false"):
            cfg[key] = val.lower() == "true"
        else:
            try:
                cfg[key] = int(val)
            except ValueError:
                cfg[key] = val
    return cfg


def parse_toml(text):
    """解析 TOML 文本：优先用标准库 tomllib（Python 3.11+），否则用扁平解析器。"""
    try:
        import tomllib

        return tomllib.loads(text)
    except Exception:
        return parse_toml_flat(text)


# ---------------------------------------------------------------------------
# 步骤 0：读取 .env 配置
# ---------------------------------------------------------------------------
def find_env_file():
    """依次查找当前目录与脚本目录下的 .env。"""
    for p in (
        os.path.join(os.getcwd(), ".env"),
        os.path.join(os.path.dirname(os.path.abspath(__file__)), ".env"),
    ):
        if os.path.exists(p):
            return p
    return None


def parse_env_value(raw):
    """解析 .env 的值：去掉匹配引号、去掉行尾注释（# 前需有空白）。"""
    raw = raw.strip()
    if not raw:
        return ""
    if raw[0] in "\"'":
        end = raw.find(raw[0], 1)  # 找闭合引号，之后的 # 视为注释
        return raw[1:end] if end != -1 else raw[1:]
    if " #" in raw:
        raw = raw.split(" #", 1)[0]
    return raw.strip()


def load_env_file(path):
    """解析 .env：KEY=value，支持 # 注释、export 前缀、单/双引号值。

    用 setdefault 写入 os.environ，保证真实环境变量优先于 .env。
    """
    with open(path, encoding="utf-8") as f:
        for line in f:
            line = line.strip()
            if not line or line.startswith("#"):
                continue
            if line.startswith("export "):
                line = line[len("export "):].strip()
            key, _, value = line.partition("=")
            key = key.strip()
            if not key:
                continue
            os.environ.setdefault(key, parse_env_value(value))


def get_settings():
    """从 os.environ（含 .env 已载入）读取部署配置，缺失项用默认值。"""
    def s(key, default=None):
        v = os.environ.get(key)
        return v if v not in (None, "") else default

    def flag(key):
        return str(os.environ.get(key, "")).strip().lower() in ("1", "true", "yes", "on")

    arch = s("DEPLOY_ARCH", "amd64")
    if arch not in ("amd64", "arm64"):
        sys.exit(f"DEPLOY_ARCH 仅支持 amd64/arm64，当前为：{arch}")

    return {
        "host": s("DEPLOY_HOST"),
        "user": s("DEPLOY_USER"),
        "password": s("DEPLOY_PASSWORD"),
        "port": int(s("DEPLOY_PORT", "22")),
        "config": s("DEPLOY_CONFIG"),
        "token": s("DEPLOY_TOKEN"),
        "web_token": s("DEPLOY_WEB_TOKEN"),
        "arch": arch,
        "binary": s("DEPLOY_BINARY"),
        "install_dir": s("DEPLOY_INSTALL_DIR"),
        "config_dir": s("DEPLOY_CONFIG_DIR"),
        "no_systemd": flag("DEPLOY_NO_SYSTEMD"),
        "dry_run": flag("DEPLOY_DRY_RUN"),
    }


# ---------------------------------------------------------------------------
# 步骤 1：交叉编译 Linux 服务端二进制
# ---------------------------------------------------------------------------
def build_binary(arch, binary_path):
    log(f"==> 交叉编译服务端 nptunnel-server (linux/{arch}) ...")
    env = dict(os.environ, CGO_ENABLED="0", GOOS="linux", GOARCH=arch)
    cmd = ["go", "build", "-trimpath", "-ldflags=-s -w", "-o", binary_path, "./cmd/nptunnel-server"]
    log("     " + " ".join(cmd))
    r = subprocess.run(cmd, env=env, cwd=REPO_ROOT, capture_output=True, text=True)
    if r.returncode != 0:
        log("编译失败：")
        log(r.stderr or r.stdout or "（无输出）")
        sys.exit(1)
    size = os.path.getsize(binary_path) / 1024
    log(f"     完成，二进制大小 {size:.0f} KiB")


def is_loopback(addr):
    """判断监听地址是否为回环地址（与 Go 侧 isLoopback 保持一致）。"""
    return addr in ("127.0.0.1", "::1", "localhost")


# ---------------------------------------------------------------------------
# 步骤 2：准备服务端配置（缺失 token / 面板令牌时自动生成强随机令牌）
# ---------------------------------------------------------------------------
def prepare_config(config_path, token, web_token=None, preserve=None):
    """返回 (本地临时配置文件路径, 生效的 token, 生效的 bind_port, 面板配置 dict)。

    preserve 为重生成时的远端配置 dict（含 web_* 字段），避免重部署丢面板配置。
    """
    defaults = {
        "bind_addr": "0.0.0.0",
        "bind_port": 7000,
        "heartbeat_interval": 10,
        "heartbeat_timeout": 30,
        "log_level": "info",
        "web_enabled": True,
        "web_addr": "0.0.0.0",
        "web_port": 7001,
        "web_token": "",
    }
    cfg = dict(defaults)

    if config_path:
        with open(config_path, encoding="utf-8") as f:
            user_cfg = parse_toml(f.read())
        cfg.update(user_cfg)
    elif preserve:
        # 未提供本地配置时，保留远端已有 web_* 配置（面板令牌 / 端口等）
        for k in ("web_enabled", "web_addr", "web_port", "web_token"):
            if k in preserve and preserve[k] is not None and preserve[k] != "":
                cfg[k] = preserve[k]

    if token:
        cfg["token"] = token
    elif not cfg.get("token") or cfg["token"] == "请修改为强随机令牌":
        cfg["token"] = secrets.token_urlsafe(24)
        log("==> 未指定 token 或为占位符，已自动生成：%s" % cfg["token"])

    # 面板令牌：显式指定优先；否则面板监听非回环地址（公网可达）且未设置时自动生成，
    # 避免部署后面板默认无鉴权（服务端默认 web_addr=0.0.0.0 公网可达）。
    if web_token:
        cfg["web_token"] = web_token
    elif cfg.get("web_enabled") and not is_loopback(cfg.get("web_addr", "")) and not cfg.get("web_token"):
        cfg["web_token"] = secrets.token_urlsafe(24)
        log("==> 面板监听非回环地址 %s 且未设置 web_token，已自动生成：" % cfg.get("web_addr"))
        log("    %s" % cfg["web_token"])

    cfg.setdefault("bind_port", defaults["bind_port"])

    fd, tmp_path = tempfile.mkstemp(suffix="-server.toml", prefix="nptunnel-")
    os.close(fd)
    write_toml(tmp_path, cfg)
    return tmp_path, cfg["token"], cfg["bind_port"], {
        "web_enabled": cfg.get("web_enabled"),
        "web_port": cfg.get("web_port"),
        "web_token": cfg.get("web_token", ""),
    }


# ---------------------------------------------------------------------------
# 步骤 3/4：SSH 连接与远程执行
# ---------------------------------------------------------------------------
def connect(host, port, user, password):
    log(f"==> 连接 {user}@{host}:{port} ...")
    ssh = paramiko.SSHClient()
    # 测试场景：自动接受未知主机密钥（生产环境请改用已知主机校验）
    ssh.set_missing_host_key_policy(paramiko.AutoAddPolicy())
    ssh.connect(host, port=port, username=user, password=password, timeout=15)
    log("     连接成功")
    return ssh


def run_remote(ssh, cmd, quiet=False):
    """执行远程命令，返回 (exit_code, stdout)。"""
    _, stdout, stderr = ssh.exec_command(cmd, timeout=60)
    out = stdout.read().decode("utf-8", "replace").strip()
    err = stderr.read().decode("utf-8", "replace").strip()
    rc = stdout.channel.recv_exit_status()
    if not quiet:
        if out:
            log(out)
        if err and rc != 0:
            log("   [stderr] " + err)
    return rc, out


def remote_home(ssh):
    _, home = run_remote(ssh, "echo $HOME", quiet=True)
    return home.strip() or "/root"


def is_root(ssh):
    rc, out = run_remote(ssh, "id -u", quiet=True)
    return rc == 0 and out.strip() == "0"


def has_systemd(ssh):
    rc, _ = run_remote(ssh, "command -v systemctl >/dev/null 2>&1", quiet=True)
    return rc == 0


def upload(ssh, local_path, remote_path):
    sftp = ssh.open_sftp()
    try:
        sftp.put(local_path, remote_path)
    finally:
        sftp.close()


def remote_config(ssh, conf_path):
    """读取远端 server.toml 配置 dict；文件不存在或解析失败返回 {}。"""
    _, out = run_remote(ssh, f"cat {conf_path} 2>/dev/null || true", quiet=True)
    if not out:
        return {}
    return parse_toml(out) or {}


def start_nohup(ssh, bin_path, conf_path, workdir):
    log("==> 使用 nohup 后台启动（非 root / 无 systemd 环境）")
    run_remote(ssh, "pkill -f 'nptunnel-server' || true", quiet=True)
    time.sleep(1)
    cmd = (
        f"cd {workdir} && nohup {bin_path} -c {conf_path} "
        f">> {workdir}/server.log 2>&1 &"
    )
    run_remote(ssh, cmd)
    time.sleep(2)


def start_systemd(ssh, bin_path, conf_path):
    log("==> 安装并启动 systemd 服务")
    unit = f"""[Unit]
Description=nptunnel server (内网穿透服务端)
After=network.target

[Service]
Type=simple
ExecStart={bin_path} -c {conf_path}
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
"""
    unit_path = "/etc/systemd/system/nptunnel.service"
    # 通过 stdin 写入 unit 文件，避免 shell 转义问题
    stdin, stdout, stderr = ssh.exec_command(f"cat > {unit_path}", timeout=15)
    stdin.write(unit)
    stdin.channel.shutdown_write()
    rc = stdout.channel.recv_exit_status()
    if rc != 0:
        log("   写入 unit 文件失败：" + stderr.read().decode("utf-8", "replace"))
        return False
    # enable 开机自启；restart 确保已运行的旧进程也加载新二进制/新配置
    run_remote(ssh, "systemctl daemon-reload && systemctl enable nptunnel && systemctl restart nptunnel")
    time.sleep(2)
    return True


def verify(ssh, ports):
    log("==> 校验部署结果")
    _, out = run_remote(ssh, "pgrep -af 'nptunnel-server' || true", quiet=True)
    if out:
        log("   进程：\n   " + out.replace("\n", "\n   "))
    else:
        log("   [警告] 未发现 nptunnel-server 进程！")
    for port in ports:
        _, out = run_remote(
            ssh,
            f"ss -tlnp 2>/dev/null | grep -E ':{port}\\b' "
            f"|| netstat -tlnp 2>/dev/null | grep -E ':{port}\\b' "
            f"|| echo NOT_FOUND",
            quiet=True,
        )
        if "NOT_FOUND" not in out:
            log(f"   端口 {port} 正在监听：\n   " + out.replace("\n", "\n   "))
        else:
            log(f"   [警告] 未检测到端口 {port} 监听（可能尚未就绪，请稍后检查日志）")


def main():
    env_file = find_env_file()
    if env_file:
        load_env_file(env_file)
        log(f"==> 已读取配置 {env_file}")
    else:
        log("==> 未找到 .env，将使用环境变量或交互输入")

    cfg = get_settings()

    if cfg["dry_run"]:
        log("==> 部署计划（DEPLOY_DRY_RUN=true，不执行）")
        log(f"   主机      : {cfg['host'] or '(待输入)'}")
        log(f"   用户      : {cfg['user'] or '(待输入)'}")
        log(f"   SSH 端口  : {cfg['port']}")
        log(f"   架构      : {cfg['arch']}")
        log(f"   本地配置  : {cfg['config'] or '(自动生成)'}")
        log(f"   token     : {cfg['token'] or '(自动生成)'}")
        log(f"   web_token : {cfg['web_token'] or '(自动生成)'}")
        return 0

    # 交互式补全必填项
    host, user, password = cfg["host"], cfg["user"], cfg["password"]
    if not host:
        host = input("远程主机 IP: ").strip()
    if not user:
        user = input("SSH 用户名: ").strip()
    if not password:
        password = getpass.getpass(f"{user}@{host} 的密码: ")

    local_bin = cfg["binary"]
    built_bin = None
    tmp_conf = None
    try:
        if not local_bin:
            os.makedirs(DIST_DIR, exist_ok=True)
            built_bin = os.path.join(DIST_DIR, f"nptunnel-server-linux-{cfg['arch']}")
            build_binary(cfg["arch"], built_bin)
            log(f"==> 交叉编译产物保留在 {built_bin}（dist/ 目录）")
        else:
            log(f"==> 使用已有二进制：{local_bin}")

        ssh = connect(host, cfg["port"], user, password)
        try:
            root = is_root(ssh)
            home = remote_home(ssh)
            sysd = has_systemd(ssh)

            bin_dir = cfg["install_dir"] or ("/usr/local/bin" if root else f"{home}/nptunnel")
            conf_dir = cfg["config_dir"] or ("/etc/nptunnel" if root else f"{home}/nptunnel")
            remote_bin = f"{bin_dir}/nptunnel-server"
            remote_conf = f"{conf_dir}/server.toml"

            # 复用远端已有 token 与 web_* 配置，避免重部署导致客户端失联 / 面板配置丢失
            remote_cfg = remote_config(ssh, remote_conf)
            token = cfg["token"] or (remote_cfg.get("token") or None)
            web_token = cfg["web_token"] or (remote_cfg.get("web_token") or None)
            tmp_conf, final_token, bind_port, web_cfg = prepare_config(
                cfg["config"], token, web_token=web_token, preserve=remote_cfg)

            log("==> 上传二进制与配置")
            run_remote(ssh, f"mkdir -p {bin_dir} {conf_dir}")
            # 运行中的二进制不可直接覆写（ETXTBSY），先传临时文件再原子替换
            upload(ssh, local_bin or built_bin, remote_bin + ".new")
            run_remote(ssh, f"mv -f {remote_bin}.new {remote_bin}")
            upload(ssh, tmp_conf, remote_conf)
            run_remote(ssh, f"chmod +x {remote_bin}")

            if (not cfg["no_systemd"]) and root and sysd:
                if not start_systemd(ssh, remote_bin, remote_conf):
                    start_nohup(ssh, remote_bin, remote_conf, conf_dir)
            else:
                mode = "root 但无 systemd" if root else "非 root 用户"
                if cfg["no_systemd"]:
                    mode += "（DEPLOY_NO_SYSTEMD=true）"
                log(f"==> 环境：{mode}，改用 nohup 启动")
                start_nohup(ssh, remote_bin, remote_conf, conf_dir)

            ports = [bind_port]
            if web_cfg.get("web_enabled"):
                ports.append(web_cfg["web_port"])
            verify(ssh, ports)
        finally:
            ssh.close()
    finally:
        if tmp_conf and os.path.exists(tmp_conf):
            os.unlink(tmp_conf)

    log("\n========== 部署完成 ==========")
    log(f"  服务端地址 : {host}:{bind_port}")
    log(f"  token      : {final_token}")
    if web_cfg.get("web_enabled"):
        log(f"  监控面板   : http://{host}:{web_cfg['web_port']}/")
        if web_cfg.get("web_token"):
            log(f"  面板令牌   : {web_cfg['web_token']}")
    log("")
    log("客户端配置 client.toml 参考：")
    log(f'  {{ "server_addr": "{host}", "server_port": {bind_port}, "token": "{final_token}", ... }}')
    log("  本机运行客户端：go run ./cmd/nptunnel-client -c client.toml")
    return 0


if __name__ == "__main__":
    sys.exit(main())
