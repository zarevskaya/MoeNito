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
import json
import os
import re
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
    "check": ["apt-get", "update"],
    "upgrade": [
        "apt-get",
        "-o", "Dpkg::Options::=--force-confdef",
        "-o", "Dpkg::Options::=--force-confold",
        "upgrade",
        "--with-new-pkgs",
        "-y",
    ],
    "autoremove": ["apt-get", "autoremove", "-y"],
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

def send_msg(conn, obj):
    try:
        conn.sendall((json.dumps(obj) + "\n").encode("utf-8"))
    except OSError:
        pass

def handle_client(conn):
    try:
        data = b""
        while b"\n" not in data and len(data) < 4096:
            chunk = conn.recv(1024)
            if not chunk:
                break
            data += chunk
        req = json.loads(data.decode("utf-8").strip() or "{}")
        action = req.get("action", "")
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

    if action not in COMMANDS:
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
        if action == "reboot":
            send_msg(conn, {"type": "log", "line": "Déclenchement du redémarrage système (systemctl reboot)..."})
            send_msg(conn, {"type": "done", "ok": True})
            subprocess.Popen(["systemctl", "reboot"])
            return

        proc = subprocess.Popen(
            COMMANDS[action],
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
            bufsize=1,
            close_fds=True,
            env=env,
        )
        assert proc.stdout is not None
        for line in proc.stdout:
            send_msg(conn, {"type": "log", "line": line.rstrip("\r\n")})
        rc = proc.wait()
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
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
UNITEOF

systemctl daemon-reload
systemctl enable --now moenito-updater.service
echo ""
echo "moenito-updater est actif sur /run/moenito/updater.sock !"
echo "Assurez-vous que votre docker-compose.yml contient le volume :"
echo "  - /run/moenito:/run/moenito"
echo "Puis redémarrez le conteneur : docker compose up -d"
`
