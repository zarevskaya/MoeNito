package collector

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"moenito/shared/protocol"
)

// UpdaterClient communique avec le micro-service hôte moenito-updater via socket Unix.
// Il n'exécute que 3 actions en liste blanche stricte : check, upgrade, reboot.
type UpdaterClient struct {
	sockPath string
}

func NewUpdaterClient(sockPath string) *UpdaterClient {
	if strings.TrimSpace(sockPath) == "" {
		sockPath = "/run/moenito/updater.sock"
	}
	return &UpdaterClient{sockPath: sockPath}
}

type updaterReq struct {
	Action string          `json:"action"`
	Params json.RawMessage `json:"params,omitempty"`
}

type updaterMsg struct {
	Type     string              `json:"type"` // "pong" | "status" | "smart" | "hardware" | "logs" | "log" | "done"
	Line     string              `json:"line,omitempty"`
	OK       bool                `json:"ok,omitempty"`
	Error    string              `json:"error,omitempty"`
	Info     *OSUpdatesInfo      `json:"info,omitempty"`
	Disks    []SmartDisk         `json:"disks,omitempty"`
	Hardware *HardwareExtra      `json:"hardware,omitempty"`
	Journal  bool                `json:"journal,omitempty"`
	Entries  []protocol.LogEntry `json:"entries,omitempty"`
}

// JournalAvailable vérifie si moenito-updater supporte l'action logs avec journalctl.
func (u *UpdaterClient) JournalAvailable(ctx context.Context) bool {
	var d net.Dialer
	d.Timeout = 2 * time.Second
	conn, err := d.DialContext(ctx, "unix", u.sockPath)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err := conn.Write([]byte(`{"action":"logs","params":{"mode":"capabilities"}}` + "\n")); err != nil {
		return false
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 16*1024), 64*1024)
	if !sc.Scan() {
		return false
	}
	var msg updaterMsg
	if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
		return false
	}
	return msg.Type == "logs" && msg.OK && msg.Journal
}

// JournalLogs interroge moenito-updater pour lire les entrées journalctl d'un scope autorisé.
func (u *UpdaterClient) JournalLogs(ctx context.Context, scope string, lines int) ([]protocol.LogEntry, error) {
	var d net.Dialer
	d.Timeout = 2 * time.Second
	conn, err := d.DialContext(ctx, "unix", u.sockPath)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(12 * time.Second))
	params, _ := json.Marshal(map[string]any{
		"mode":  "journal",
		"scope": scope,
		"lines": lines,
	})
	raw, _ := json.Marshal(updaterReq{Action: "logs", Params: params})
	if _, err := conn.Write(append(raw, '\n')); err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
	if !sc.Scan() {
		return nil, errors.New("aucune réponse logs de moenito-updater")
	}
	var msg updaterMsg
	if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
		return nil, err
	}
	if msg.Type != "logs" || !msg.OK {
		if msg.Error != "" {
			return nil, errors.New(msg.Error)
		}
		return nil, errors.New("journalctl indisponible")
	}
	return msg.Entries, nil
}

// Hardware interroge moenito-updater pour obtenir les métriques NVIDIA (nvidia-smi) et ZFS (zpool).
func (u *UpdaterClient) Hardware(ctx context.Context) (*HardwareExtra, error) {
	var d net.Dialer
	d.Timeout = 2 * time.Second
	conn, err := d.DialContext(ctx, "unix", u.sockPath)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write([]byte(`{"action":"hardware"}` + "\n")); err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 32*1024), 256*1024)
	if !sc.Scan() {
		return nil, errors.New("aucune réponse hardware de moenito-updater")
	}
	var msg updaterMsg
	if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
		return nil, err
	}
	if msg.Type != "hardware" || !msg.OK || msg.Hardware == nil {
		return nil, errors.New("hardware indisponible")
	}
	return msg.Hardware, nil
}

// Smart interroge moenito-updater pour obtenir l'état SMART des disques (si smartctl est installé).
func (u *UpdaterClient) Smart(ctx context.Context) ([]SmartDisk, error) {
	var d net.Dialer
	d.Timeout = 2 * time.Second
	conn, err := d.DialContext(ctx, "unix", u.sockPath)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if _, err := conn.Write([]byte(`{"action":"smart"}` + "\n")); err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), 256*1024)
	if !sc.Scan() {
		return nil, errors.New("aucune réponse smart de moenito-updater")
	}
	var msg updaterMsg
	if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
		return nil, err
	}
	if msg.Type != "smart" || !msg.OK {
		return nil, errors.New("smart indisponible")
	}
	return msg.Disks, nil
}

// Status interroge moenito-updater pour obtenir la liste exacte des paquets upgradables via simulation APT.
func (u *UpdaterClient) Status(ctx context.Context) (*OSUpdatesInfo, error) {
	var d net.Dialer
	d.Timeout = 2 * time.Second
	conn, err := d.DialContext(ctx, "unix", u.sockPath)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if _, err := conn.Write([]byte(`{"action":"status"}` + "\n")); err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), 256*1024)
	if !sc.Scan() {
		return nil, errors.New("aucune réponse status de moenito-updater")
	}
	var msg updaterMsg
	if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
		return nil, err
	}
	if msg.Type != "status" || !msg.OK || msg.Info == nil {
		return nil, errors.New("status indisponible")
	}
	return msg.Info, nil
}

// Available vérifie si le socket moenito-updater est présent et répond au ping.
func (u *UpdaterClient) Available(ctx context.Context) bool {
	var d net.Dialer
	d.Timeout = 2 * time.Second
	conn, err := d.DialContext(ctx, "unix", u.sockPath)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte(`{"action":"ping"}` + "\n")); err != nil {
		return false
	}
	sc := bufio.NewScanner(conn)
	if !sc.Scan() {
		return false
	}
	var msg updaterMsg
	if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
		return false
	}
	return msg.Type == "pong" && msg.OK
}

// Run exécute une action en liste blanche ("check", "upgrade", "autoremove", "reboot", "fail2ban_configure")
// et diffuse les lignes de log en temps réel.
func (u *UpdaterClient) Run(ctx context.Context, action string, params json.RawMessage, onLine func(string)) error {
	switch action {
	case "check", "upgrade", "reboot", "autoremove", "fail2ban_configure":
	default:
		return fmt.Errorf("action non autorisée : %s", action)
	}

	var d net.Dialer
	d.Timeout = 5 * time.Second
	conn, err := d.DialContext(ctx, "unix", u.sockPath)
	if err != nil {
		return fmt.Errorf("moenito-updater inaccessible (%s) : %w", u.sockPath, err)
	}
	defer conn.Close()

	// Annulation propre si le contexte expire
	doneWatch := make(chan struct{})
	defer close(doneWatch)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-doneWatch:
		}
	}()

	raw, _ := json.Marshal(updaterReq{Action: action, Params: params})
	if _, err := conn.Write(append(raw, '\n')); err != nil {
		return err
	}

	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), 256*1024)
	for sc.Scan() {
		var msg updaterMsg
		if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
			continue
		}
		switch msg.Type {
		case "log":
			if onLine != nil && msg.Line != "" {
				onLine(msg.Line)
			}
		case "done":
			if !msg.OK {
				if msg.Error != "" {
					return errors.New(msg.Error)
				}
				return errors.New("échec de l'opération système")
			}
			return nil
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if action == "reboot" {
		return nil
	}
	return errors.New("connexion fermée prématurément par moenito-updater")
}
