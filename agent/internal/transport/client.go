package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"moenito/agent/internal/collector"
	"moenito/agent/internal/config"
	"moenito/shared/protocol"
)

type Client struct {
	cfg       *config.Config
	version   string
	sys       *collector.SystemCollector
	docker    *collector.DockerCollector
	exts      *collector.Registry
	osUpdates *collector.OSUpdatesCollector
	security  *collector.SecurityCollector
	updater   *collector.UpdaterClient
	logs      *collector.LogsCollector
	log       *slog.Logger
}

func NewClient(
	cfg *config.Config,
	version string,
	sys *collector.SystemCollector,
	docker *collector.DockerCollector,
	exts *collector.Registry,
	osUpdates *collector.OSUpdatesCollector,
	security *collector.SecurityCollector,
	updater *collector.UpdaterClient,
	logs *collector.LogsCollector,
	log *slog.Logger,
) *Client {
	return &Client{
		cfg:       cfg,
		version:   version,
		sys:       sys,
		docker:    docker,
		exts:      exts,
		osUpdates: osUpdates,
		security:  security,
		updater:   updater,
		logs:      logs,
		log:       log,
	}
}

func (c *Client) Run(ctx context.Context) {
	backoff := time.Second
	const maxBackoff = 30 * time.Second

	for {
		if ctx.Err() != nil {
			return
		}
		err := c.connectAndServe(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			c.log.Warn("hub connection closed", "error", err, "retry_in", backoff.String())
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (c *Client) connectAndServe(ctx context.Context) error {
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, _, err := dialer.DialContext(ctx, c.cfg.HubURL, nil)
	if err != nil {
		return fmt.Errorf("dial %s: %w", c.cfg.HubURL, err)
	}
	defer conn.Close()
	conn.SetReadLimit(protocol.MaxMessageBytes)

	var writeMu sync.Mutex
	writeRaw := func(raw []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteMessage(websocket.TextMessage, raw)
	}

	caps := []string{"system"}
	dockerOK := false
	if c.docker != nil && !c.cfg.DisableDocker {
		if err := c.docker.Check(ctx); err != nil {
			c.log.Warn("docker collector unavailable", "host", c.cfg.DockerHost, "error", err)
		} else {
			dockerOK = true
			caps = append(caps, "docker")
		}
	}
	if c.exts != nil {
		caps = append(caps, c.exts.Capabilities()...)
	}
	updaterOK := c.updater != nil && c.updater.Available(ctx)
	if updaterOK {
		caps = append(caps, "os_upgrade")
	}
	if c.logs != nil {
		caps = append(caps, "logs")
	}

	meta := c.sys.HostInfo(ctx, c.cfg.Hostname)
	hello := protocol.HelloPayload{
		Token:        c.cfg.Token,
		AgentVersion: c.version,
		Hostname:     meta.Hostname,
		OS:           meta.OS,
		Arch:         meta.Arch,
		Kernel:       meta.Kernel,
		CPUCores:     meta.CPUCores,
		MemTotal:     meta.MemTotal,
		Capabilities: caps,
	}
	rawHello, err := protocol.EncodeEnvelope(protocol.TypeHello, time.Now().Unix(), hello)
	if err != nil {
		return err
	}
	if err := writeRaw(rawHello); err != nil {
		return fmt.Errorf("send hello: %w", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, ackBytes, err := conn.ReadMessage()
	if err != nil {
		return fmt.Errorf("read hello_ack: %w", err)
	}
	var env protocol.Envelope
	if err := json.Unmarshal(ackBytes, &env); err != nil {
		return fmt.Errorf("decode hello_ack: %w", err)
	}
	if env.Type == protocol.TypeError {
		var ep protocol.ErrorPayload
		_ = json.Unmarshal(env.Payload, &ep)
		return fmt.Errorf("hub rejected agent (%s): %s", ep.Code, ep.Message)
	}
	if env.Type != protocol.TypeHelloAck {
		return errors.New("unexpected handshake response from hub")
	}
	var ack protocol.HelloAckPayload
	if err := json.Unmarshal(env.Payload, &ack); err != nil {
		return fmt.Errorf("decode hello_ack payload: %w", err)
	}

	interval := c.cfg.Interval
	if ack.PushIntervalSec >= 2 && ack.PushIntervalSec <= 300 {
		interval = time.Duration(ack.PushIntervalSec) * time.Second
	}
	c.log.Info("connected to hub", "agent_id", ack.AgentID, "name", ack.Name, "interval", interval.String(), "docker", dockerOK, "os_upgrade", updaterOK)

	connCtx, cancelConn := context.WithCancel(ctx)
	defer cancelConn()

	// Reader goroutine : reçoit les commandes du Hub et détecte la fermeture
	readErr := make(chan error, 1)
	go func() {
		_ = conn.SetReadDeadline(time.Time{})
		for {
			_, msgBytes, err := conn.ReadMessage()
			if err != nil {
				readErr <- err
				return
			}
			var msg protocol.Envelope
			if err := json.Unmarshal(msgBytes, &msg); err != nil {
				continue
			}
			if msg.Type == protocol.TypeCommand {
				var cmd protocol.CommandPayload
				if err := json.Unmarshal(msg.Payload, &cmd); err == nil && cmd.JobID != "" {
					go c.handleCommand(connCtx, cmd, writeRaw)
				}
			} else if msg.Type == protocol.TypeLogsRequest {
				var req protocol.LogsRequestPayload
				if err := json.Unmarshal(msg.Payload, &req); err == nil && req.RequestID != "" {
					go c.handleLogsRequest(connCtx, req, writeRaw)
				}
			}
		}
	}()

	// Envoi immédiat au démarrage puis toutes les `interval`
	if err := c.pushMetrics(connCtx, writeRaw, dockerOK); err != nil {
		return err
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	pingTicker := time.NewTicker(20 * time.Second)
	defer pingTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			writeMu.Lock()
			_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "shutdown"), time.Now().Add(2*time.Second))
			writeMu.Unlock()
			return ctx.Err()
		case err := <-readErr:
			return err
		case <-pingTicker.C:
			writeMu.Lock()
			err := conn.WriteControl(websocket.PingMessage, []byte("keepalive"), time.Now().Add(5*time.Second))
			writeMu.Unlock()
			if err != nil {
				return fmt.Errorf("websocket ping: %w", err)
			}
		case <-ticker.C:
			if err := c.pushMetrics(connCtx, writeRaw, dockerOK); err != nil {
				return err
			}
		}
	}
}

func (c *Client) handleLogsRequest(ctx context.Context, req protocol.LogsRequestPayload, writeRaw func([]byte) error) {
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	var resp protocol.LogsResponsePayload
	if c.logs == nil {
		resp = protocol.LogsResponsePayload{
			RequestID: req.RequestID,
			OK:        false,
			Error:     "collecteur de logs désactivé sur cet agent",
		}
	} else {
		resp = c.logs.HandleRequest(reqCtx, req)
	}
	raw, err := protocol.EncodeEnvelope(protocol.TypeLogsResponse, time.Now().Unix(), resp)
	if err == nil {
		_ = writeRaw(raw)
	}
}

func (c *Client) handleCommand(ctx context.Context, cmd protocol.CommandPayload, writeRaw func([]byte) error) {
	start := time.Now()
	sendResult := func(status, errMsg string, osUpd, secRaw json.RawMessage) {
		raw, err := protocol.EncodeEnvelope(protocol.TypeCommandResult, time.Now().Unix(), protocol.CommandResultPayload{
			JobID:      cmd.JobID,
			Status:     status,
			Error:      errMsg,
			DurationMs: time.Since(start).Milliseconds(),
			OSUpdates:  osUpd,
			Security:   secRaw,
		})
		if err == nil {
			_ = writeRaw(raw)
		}
	}

	var action string
	switch cmd.Action {
	case protocol.ActionOSCheck:
		action = "check"
	case protocol.ActionOSUpgrade:
		action = "upgrade"
	case protocol.ActionOSReboot:
		action = "reboot"
	case protocol.ActionOSAutoremove:
		action = "autoremove"
	case protocol.ActionFail2banConfigure:
		action = "fail2ban_configure"
	default:
		sendResult("error", "action non supportée", nil, nil)
		return
	}

	if c.updater == nil {
		sendResult("error", "moenito-updater non configuré sur cet agent", nil, nil)
		return
	}

	timeout := 20 * time.Minute
	if action == "check" {
		timeout = 3 * time.Minute
	} else if action == "reboot" {
		timeout = 30 * time.Second
	} else if action == "fail2ban_configure" {
		timeout = 5 * time.Minute
	}
	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	err := c.updater.Run(cmdCtx, action, cmd.Params, func(line string) {
		raw, encErr := protocol.EncodeEnvelope(protocol.TypeCommandLog, time.Now().Unix(), protocol.CommandLogPayload{
			JobID: cmd.JobID,
			Line:  line,
		})
		if encErr == nil {
			_ = writeRaw(raw)
		}
	})

	var freshOS json.RawMessage
	if c.osUpdates != nil && action != "reboot" && action != "fail2ban_configure" {
		c.osUpdates.InvalidateCache()
		if raw, colErr := c.osUpdates.Collect(ctx); colErr == nil {
			freshOS = raw
		}
	}
	var freshSec json.RawMessage
	if c.security != nil && action == "fail2ban_configure" {
		c.security.InvalidateCache()
		if raw, colErr := c.security.Collect(ctx); colErr == nil {
			freshSec = raw
		}
	}

	if err != nil {
		sendResult("error", err.Error(), freshOS, freshSec)
		return
	}
	sendResult("ok", "", freshOS, freshSec)
}

func (c *Client) pushMetrics(ctx context.Context, writeRaw func([]byte) error, dockerOK bool) error {
	collectCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	payload := protocol.MetricsPayload{
		System: c.sys.Collect(collectCtx),
	}
	if dockerOK {
		if list, err := c.docker.Collect(collectCtx); err == nil {
			payload.Containers = list
		} else {
			c.log.Warn("docker collect failed", "error", err)
		}
	}
	if c.exts != nil {
		payload.Extensions = c.exts.CollectAll(collectCtx)
	}

	raw, err := protocol.EncodeEnvelope(protocol.TypeMetrics, time.Now().Unix(), payload)
	if err != nil {
		return err
	}
	return writeRaw(raw)
}
