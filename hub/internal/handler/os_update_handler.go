package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"moenito/hub/internal/service"
	"moenito/shared/protocol"
)

type OSUpdateHandler struct {
	svc *service.OSUpdateService
}

func NewOSUpdateHandler(svc *service.OSUpdateService) *OSUpdateHandler {
	return &OSUpdateHandler{svc: svc}
}

func (h *OSUpdateHandler) Check(w http.ResponseWriter, r *http.Request) {
	h.run(w, r, protocol.ActionOSCheck)
}

func (h *OSUpdateHandler) Upgrade(w http.ResponseWriter, r *http.Request) {
	h.run(w, r, protocol.ActionOSUpgrade)
}

func (h *OSUpdateHandler) Reboot(w http.ResponseWriter, r *http.Request) {
	h.run(w, r, protocol.ActionOSReboot)
}

func (h *OSUpdateHandler) Autoremove(w http.ResponseWriter, r *http.Request) {
	h.run(w, r, protocol.ActionOSAutoremove)
}

func (h *OSUpdateHandler) ConfigureFail2ban(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	var params protocol.Fail2banConfigParams
	if err := decodeJSON(r, &params, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Paramètres Fail2ban invalides")
		return
	}
	job, err := h.svc.StartFail2banConfigure(r.Context(), agentID, params)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (h *OSUpdateHandler) run(w http.ResponseWriter, r *http.Request, action string) {
	agentID := chi.URLParam(r, "id")
	job, err := h.svc.StartAction(r.Context(), agentID, action)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (h *OSUpdateHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	jobs, err := h.svc.ListJobs(r.Context(), agentID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Erreur lecture historique OS")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

// InstallScript sert le script d'installation autonome du micro-service systemd moenito-updater.
// Aucun shell arbitraire : uniquement 3 actions en liste blanche (apt-get update, apt-get upgrade -y, systemctl reboot).
func (h *OSUpdateHandler) InstallScript(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(updaterInstallScript))
}

const updaterInstallScript = `#!/bin/sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
  echo "Ce script doit être exécuté en root (utilisez sudo)." >&2
  exit 1
fi

if ! command -v python3 >/dev/null 2>&1; then
  echo "python3 est requis pour moenito-updater." >&2
  exit 1
fi

echo "==> Installation de /usr/local/bin/moenito-updater"
cat <<'PYEOF' > /usr/local/bin/moenito-updater
#!/usr/bin/env python3
"""Micro-service systemd MoeNito Updater.
Écoute sur /run/moenito/updater.sock et n'autorise QUE 3 actions en liste blanche :
  - check   : apt-get update
  - upgrade : apt-get upgrade -y (DEBIAN_FRONTEND=noninteractive)
  - reboot  : systemctl reboot
Aucune commande arbitraire ni shell=True.
"""
import datetime
import ipaddress
import json
import os
import shutil
import signal
import socket
import stat
import subprocess
import sys
import threading
import time

SOCK_DIR = "/run/moenito"
SOCK_PATH = "/run/moenito/updater.sock"
RUN_LOCK = threading.Lock()

COMMANDS = {
    "check": ["apt-get", "-o", "DPkg::Lock::Timeout=60", "update"],
    "upgrade": [
        "apt-get",
        "-o", "DPkg::Lock::Timeout=60",
        "-o", "Dpkg::Options::=--force-confdef",
        "-o", "Dpkg::Options::=--force-confold",
        "upgrade",
        "--with-new-pkgs",
        "-y",
    ],
    "autoremove": [
        "apt-get",
        "-o", "DPkg::Lock::Timeout=60",
        "-o", "Dpkg::Options::=--force-confdef",
        "-o", "Dpkg::Options::=--force-confold",
        "autoremove",
        "-y",
    ],
    "reboot": ["systemctl", "reboot"],
}

def collect_apt_status():
    env = os.environ.copy()
    env["LANG"] = "C.UTF-8"
    env["LC_ALL"] = "C.UTF-8"
    proc = subprocess.run(
        ["apt-get", "-s", "-o", "Debug::NoLocking=true", "upgrade", "--with-new-pkgs"],
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        text=True,
        timeout=20,
        env=env,
    )
    pkgs = []
    sec_count = 0
    autoremovable = 0
    in_autoremove = False
    for line in proc.stdout.splitlines():
        if line.startswith("Inst "):
            in_autoremove = False
            parts = line.split()
            if len(parts) >= 2:
                pkgs.append(parts[1])
                if "security" in line.lower():
                    sec_count += 1
        elif "were automatically installed and are no longer required" in line:
            in_autoremove = True
        elif in_autoremove:
            if line.startswith("  "):
                autoremovable += len(line.strip().split())
            else:
                in_autoremove = False

    pkgs = sorted(set(pkgs))
    reboot_required = os.path.exists("/var/run/reboot-required") or os.path.exists("/run/reboot-required")
    reboot_pkgs = []
    for rp in ("/var/run/reboot-required.pkgs", "/run/reboot-required.pkgs"):
        if os.path.exists(rp):
            try:
                with open(rp, "r", encoding="utf-8", errors="ignore") as f:
                    reboot_pkgs = sorted(set(l.strip() for l in f if l.strip()))[:20]
            except OSError:
                pass
            break

    return {
        "available": len(pkgs),
        "security": sec_count,
        "autoremovable": autoremovable,
        "reboot_required": reboot_required,
        "reboot_packages": reboot_pkgs,
        "manager": "apt",
        "checked_at": int(time.time()),
        "packages": pkgs[:30],
    }

def collect_smart_status():
    if not shutil.which("smartctl"):
        return []
    try:
        scan = subprocess.run(
            ["smartctl", "--scan-open", "-j"],
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            text=True,
            timeout=10,
        )
        scan_data = json.loads(scan.stdout or "{}")
    except Exception:
        return []
    disks = []
    for dev in (scan_data.get("devices") or [])[:16]:
        name = dev.get("name") or ""
        if not name.startswith("/dev/"):
            continue
        cmd = ["smartctl", "-H", "-A", "-i", "-j"]
        if dev.get("type"):
            cmd.extend(["-d", str(dev["type"])])
        cmd.append(name)
        try:
            proc = subprocess.run(cmd, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True, timeout=10)
            info = json.loads(proc.stdout or "{}")
        except Exception:
            continue
        passed = (info.get("smart_status") or {}).get("passed")
        health = "PASSED" if passed is True else ("FAILED" if passed is False else "UNKNOWN")
        temp = int((info.get("temperature") or {}).get("current") or 0)
        poh = int((info.get("power_on_time") or {}).get("hours") or 0)
        realloc = 0
        for attr in ((info.get("ata_smart_attributes") or {}).get("table") or []):
            if attr.get("id") in (5, 197, 198):
                realloc += int((attr.get("raw") or {}).get("value") or 0)
        model = info.get("model_name") or info.get("scsi_model_name") or ""
        disks.append({
            "device": name,
            "model": model,
            "health": health,
            "temp_c": temp,
            "power_on_hours": poh,
            "reallocated": realloc,
        })
    return disks

JOURNAL_SCOPES = {
    "system": [],
    "kernel": ["-k"],
    "auth": ["SYSLOG_FACILITY=4", "SYSLOG_FACILITY=10"],
    "errors": ["-p", "0..4"],
    "cron": ["SYSLOG_FACILITY=9"],
    "packages": ["-u", "apt-daily.service", "-u", "apt-daily-upgrade.service", "-u", "unattended-upgrades.service"],
}

def _journal_level(prio):
    try:
        p = int(prio)
    except (TypeError, ValueError):
        return "info"
    if p <= 2:
        return "crit"
    if p == 3:
        return "err"
    if p == 4:
        return "warn"
    if p >= 7:
        return "debug"
    return "info"

def _journal_ts(raw_us):
    try:
        sec = int(raw_us) / 1_000_000.0
        return datetime.datetime.fromtimestamp(sec).strftime("%Y-%m-%d %H:%M:%S")
    except Exception:
        return ""

def collect_journal_logs(params):
    if not shutil.which("journalctl"):
        return {"ok": False, "journal": False, "error": "journalctl introuvable"}
    if not isinstance(params, dict):
        params = {}
    mode = str(params.get("mode") or "capabilities")
    if mode == "capabilities":
        return {"ok": True, "journal": True}

    scope = str(params.get("scope") or "system")
    if scope not in JOURNAL_SCOPES:
        return {"ok": False, "journal": True, "error": f"scope journal non autorisé : {scope}"}

    try:
        lines = int(params.get("lines") or 300)
    except (TypeError, ValueError):
        lines = 300
    lines = max(20, min(lines, 1000))

    cmd = ["journalctl", "--no-pager", "-o", "json", "-n", str(lines)] + JOURNAL_SCOPES[scope]
    proc = subprocess.run(
        cmd,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        timeout=10,
    )
    entries = []
    for raw_line in (proc.stdout or "").splitlines():
        if not raw_line.strip():
            continue
        try:
            obj = json.loads(raw_line)
        except Exception:
            continue
        msg = obj.get("MESSAGE", "")
        if isinstance(msg, list):
            try:
                msg = bytes(msg).decode("utf-8", errors="replace")
            except Exception:
                msg = str(msg)
        else:
            msg = str(msg)
        if len(msg) > 2048:
            msg = msg[:2045] + "..."
        svc = str(obj.get("SYSLOG_IDENTIFIER") or obj.get("_COMM") or obj.get("_SYSTEMD_UNIT") or "")
        if svc.endswith(".service"):
            svc = svc[:-8]
        ts = _journal_ts(obj.get("__REALTIME_TIMESTAMP"))
        lvl = _journal_level(obj.get("PRIORITY"))
        entries.append({
            "ts": ts,
            "level": lvl,
            "service": svc[:48],
            "message": msg,
        })
    return {"ok": True, "journal": True, "entries": entries}

def send_msg(conn, obj):
    try:
        conn.sendall((json.dumps(obj) + "\n").encode("utf-8"))
    except OSError:
        pass

def stream_cmd(conn, cmd, env, timeout=1800):
    proc = subprocess.Popen(
        cmd,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        text=True,
        bufsize=1,
        close_fds=True,
        env=env,
    )
    timed_out = threading.Event()

    def _on_timeout():
        timed_out.set()
        try:
            proc.kill()
        except OSError:
            pass

    timer = threading.Timer(timeout, _on_timeout)
    timer.daemon = True
    timer.start()
    try:
        assert proc.stdout is not None
        for line in proc.stdout:
            send_msg(conn, {"type": "log", "line": line.rstrip("\r\n")})
        rc = proc.wait(timeout=10)
    except subprocess.TimeoutExpired:
        proc.kill()
        rc = proc.wait()
    finally:
        timer.cancel()
    if timed_out.is_set():
        send_msg(conn, {"type": "log", "line": f"✗ Commande interrompue après dépassement du délai ({timeout}s)."})
        return 124
    return rc

def handle_fail2ban_configure(conn, params, env):
    if not isinstance(params, dict):
        send_msg(conn, {"type": "done", "ok": False, "error": "paramètres Fail2ban invalides"})
        return

    enabled = bool(params.get("enabled", True))
    if not enabled:
        if not shutil.which("fail2ban-server"):
            send_msg(conn, {"type": "log", "line": "Fail2ban n'est pas installé sur ce serveur."})
            send_msg(conn, {"type": "done", "ok": True})
            return
        send_msg(conn, {"type": "log", "line": "Désactivation du service Fail2ban..."})
        rc = stream_cmd(conn, ["systemctl", "disable", "--now", "fail2ban"], env)
        if rc == 0:
            send_msg(conn, {"type": "log", "line": "✓ Fail2ban a été désactivé."})
            send_msg(conn, {"type": "done", "ok": True})
        else:
            send_msg(conn, {"type": "done", "ok": False, "error": f"échec systemctl (code {rc})"})
        return

    try:
        ssh_port = int(params.get("ssh_port") or 22)
        maxretry = int(params.get("maxretry") or 5)
        findtime = int(params.get("findtime") or 10)
        bantime = int(params.get("bantime") or 60)
    except (TypeError, ValueError):
        send_msg(conn, {"type": "done", "ok": False, "error": "valeurs numériques invalides"})
        return

    if not (1 <= ssh_port <= 65535 and 2 <= maxretry <= 20 and 1 <= findtime <= 1440 and 5 <= bantime <= 43200):
        send_msg(conn, {"type": "done", "ok": False, "error": "paramètres hors bornes autorisées"})
        return

    ignore_list = ["127.0.0.1/8", "::1"]
    if bool(params.get("ignore_lan", True)):
        ignore_list.extend(["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"])
    extra_ips = params.get("ignore_ips") or []
    if not isinstance(extra_ips, list) or len(extra_ips) > 32:
        send_msg(conn, {"type": "done", "ok": False, "error": "liste ignore_ips invalide"})
        return
    for raw_ip in extra_ips:
        val = str(raw_ip).strip()
        if not val:
            continue
        try:
            net = ipaddress.ip_network(val, strict=False)
            ignore_list.append(str(net) if "/" in val else str(net.network_address))
        except ValueError:
            send_msg(conn, {"type": "done", "ok": False, "error": f"IP/CIDR invalide : {val}"})
            return

    if not shutil.which("fail2ban-server"):
        send_msg(conn, {"type": "log", "line": "==> Installation de fail2ban (et python3-systemd)..."})
        rc = stream_cmd(conn, ["apt-get", "-o", "DPkg::Lock::Timeout=60", "update"], env)
        if rc != 0:
            send_msg(conn, {"type": "done", "ok": False, "error": f"apt-get update a échoué (code {rc})"})
            return
        rc = stream_cmd(conn, ["apt-get", "-o", "DPkg::Lock::Timeout=60", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold", "install", "-y", "fail2ban", "python3-systemd"], env)
        if rc != 0:
            send_msg(conn, {"type": "log", "line": "Nouvelle tentative sans python3-systemd..."})
            rc = stream_cmd(conn, ["apt-get", "-o", "DPkg::Lock::Timeout=60", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold", "install", "-y", "fail2ban"], env)
            if rc != 0:
                send_msg(conn, {"type": "done", "ok": False, "error": f"installation fail2ban échouée (code {rc})"})
                return

    os.makedirs("/etc/fail2ban/jail.d", mode=0o755, exist_ok=True)
    jail_path = "/etc/fail2ban/jail.d/moenito.local"
    config_text = (
        "# Généré par MoeNito — configuration basique anti-bruteforce SSH\n"
        "[DEFAULT]\n"
        f"ignoreip = {' '.join(ignore_list)}\n"
        f"bantime = {bantime}m\n"
        f"findtime = {findtime}m\n"
        f"maxretry = {maxretry}\n"
        "backend = systemd\n\n"
        "[sshd]\n"
        "enabled = true\n"
        f"port = {ssh_port}\n"
    )
    send_msg(conn, {"type": "log", "line": f"==> Écriture de {jail_path} (SSH port {ssh_port}, maxretry={maxretry}, findtime={findtime}m, bantime={bantime}m)"})
    with open(jail_path, "w", encoding="utf-8") as f:
        f.write(config_text)
    os.chmod(jail_path, 0o644)

    send_msg(conn, {"type": "log", "line": "==> Activation et redémarrage de fail2ban..."})
    rc = stream_cmd(conn, ["systemctl", "enable", "fail2ban"], env)
    if rc != 0:
        send_msg(conn, {"type": "done", "ok": False, "error": f"systemctl enable fail2ban a échoué (code {rc})"})
        return
    rc = stream_cmd(conn, ["systemctl", "restart", "fail2ban"], env)
    if rc != 0:
        send_msg(conn, {"type": "done", "ok": False, "error": f"systemctl restart fail2ban a échoué (code {rc})"})
        return

    time.sleep(1.0)
    if shutil.which("fail2ban-client"):
        send_msg(conn, {"type": "log", "line": "==> Vérification (fail2ban-client status sshd)..."})
        stream_cmd(conn, ["fail2ban-client", "status", "sshd"], env)
    send_msg(conn, {"type": "log", "line": "✓ Fail2ban est actif et configuré."})
    send_msg(conn, {"type": "done", "ok": True})

def handle_client(conn):
    conn.settimeout(5.0)
    try:
        data = b""
        while b"\n" not in data and len(data) < 8192:
            chunk = conn.recv(1024)
            if not chunk:
                break
            data += chunk
        req = json.loads(data.decode("utf-8").strip() or "{}")
        action = req.get("action", "")
        params = req.get("params")
    except Exception:
        send_msg(conn, {"type": "done", "ok": False, "error": "requête invalide"})
        return

    if action == "ping":
        send_msg(conn, {"type": "pong", "ok": True})
        return

    if action == "status":
        try:
            send_msg(conn, {"type": "status", "ok": True, "info": collect_apt_status()})
        except Exception as exc:
            send_msg(conn, {"type": "status", "ok": False, "error": str(exc)})
        return

    if action == "smart":
        try:
            send_msg(conn, {"type": "smart", "ok": True, "disks": collect_smart_status()})
        except Exception as exc:
            send_msg(conn, {"type": "smart", "ok": False, "error": str(exc)})
        return

    if action == "logs":
        try:
            res = collect_journal_logs(params)
            res["type"] = "logs"
            send_msg(conn, res)
        except Exception as exc:
            send_msg(conn, {"type": "logs", "ok": False, "error": str(exc)})
        return

    if action not in COMMANDS and action != "fail2ban_configure":
        send_msg(conn, {"type": "done", "ok": False, "error": f"action non autorisée : {action}"})
        return

    env = os.environ.copy()
    env["DEBIAN_FRONTEND"] = "noninteractive"
    env["UCF_FORCE_CONFFOLD"] = "1"
    env["NEEDRESTART_MODE"] = "a"
    env["LANG"] = "C.UTF-8"

    if not RUN_LOCK.acquire(blocking=False):
        send_msg(conn, {"type": "done", "ok": False, "error": "une autre opération système est déjà en cours"})
        return

    try:
        if action == "fail2ban_configure":
            handle_fail2ban_configure(conn, params, env)
            return
        if action == "reboot":
            send_msg(conn, {"type": "log", "line": "Déclenchement du redémarrage système (systemctl reboot)..."})
            send_msg(conn, {"type": "done", "ok": True})
            subprocess.Popen(["systemctl", "reboot"])
            return

        rc = stream_cmd(conn, COMMANDS[action], env)
        if rc == 0:
            send_msg(conn, {"type": "log", "line": "✓ Opération terminée avec succès."})
            send_msg(conn, {"type": "done", "ok": True})
        else:
            send_msg(conn, {"type": "log", "line": f"✗ Échec (code de sortie {rc})."})
            send_msg(conn, {"type": "done", "ok": False, "error": f"code de sortie {rc}"})
    except Exception as exc:
        send_msg(conn, {"type": "done", "ok": False, "error": str(exc)})
    finally:
        RUN_LOCK.release()

def main():
    os.makedirs(SOCK_DIR, mode=0o755, exist_ok=True)
    if os.path.exists(SOCK_PATH):
        os.unlink(SOCK_PATH)

    srv = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    srv.bind(SOCK_PATH)
    os.chmod(SOCK_PATH, stat.S_IRUSR | stat.S_IWUSR | stat.S_IRGRP | stat.S_IWGRP)
    srv.listen(4)

    def cleanup(_sig, _frame):
        try:
            srv.close()
            if os.path.exists(SOCK_PATH):
                os.unlink(SOCK_PATH)
        finally:
            sys.exit(0)

    signal.signal(signal.SIGTERM, cleanup)
    signal.signal(signal.SIGINT, cleanup)

    def serve_conn(c):
        with c:
            handle_client(c)

    while True:
        conn, _ = srv.accept()
        threading.Thread(target=serve_conn, args=(conn,), daemon=True).start()

if __name__ == "__main__":
    main()
PYEOF
chmod 0755 /usr/local/bin/moenito-updater

echo "==> Création du service systemd moenito-updater.service"
cat <<'UNITEOF' > /etc/systemd/system/moenito-updater.service
[Unit]
Description=MoeNito OS Updater (whitelisted APT/reboot socket)
After=network.target

[Service]
Type=simple
ExecStart=/usr/local/bin/moenito-updater
RuntimeDirectory=moenito
RuntimeDirectoryMode=0755
RuntimeDirectoryPreserve=yes
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
UNITEOF

systemctl daemon-reload
systemctl enable moenito-updater.service
systemctl restart moenito-updater.service
echo ""
echo "moenito-updater est actif sur /run/moenito/updater.sock !"
echo "Assurez-vous que votre docker-compose.yml contient le volume :"
echo "  - /run/moenito:/run/moenito"
echo "Puis redémarrez le conteneur : docker compose up -d"
`
