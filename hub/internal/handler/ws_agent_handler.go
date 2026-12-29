package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"moenito/hub/internal/config"
	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/service"
	"moenito/shared/protocol"
)

type WSAgentHandler struct {
	ingest  *service.IngestService
	osUpd   *service.OSUpdateService
	logs    *service.LogsService
	state   *hubstate.Registry
	cfg     *config.Config
	log     *slog.Logger
	limiter *loginLimiter
}

func NewWSAgentHandler(ingest *service.IngestService, osUpd *service.OSUpdateService, logs *service.LogsService, state *hubstate.Registry, cfg *config.Config, log *slog.Logger) *WSAgentHandler {
	return &WSAgentHandler{ingest: ingest, osUpd: osUpd, logs: logs, state: state, cfg: cfg, log: log, limiter: newLoginLimiter()}
}

// ResetRateLimiter efface les blocages par IP (utile après la restauration d'une sauvegarde d'agents).
func (h *WSAgentHandler) ResetRateLimiter() {
	if h != nil && h.limiter != nil {
		h.limiter.resetAll()
	}
}

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  8192,
	WriteBufferSize: 8192,
	// L'authentification se fait par token unique dans le handshake hello.
	CheckOrigin: func(_ *http.Request) bool { return true },
}

func (h *WSAgentHandler) Handle(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, h.cfg.TrustProxy)
	if !h.limiter.allow(ip) {
		writeErr(w, http.StatusTooManyRequests, "Trop de tentatives d'authentification agent")
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(protocol.MaxMessageBytes)

	// 1) Handshake hello obligatoire sous 10s
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, raw, err := conn.ReadMessage()
	if err != nil {
		return
	}
	var env protocol.Envelope
	if err := json.Unmarshal(raw, &env); err != nil || protocol.ValidateEnvelope(&env) != nil || env.Type != protocol.TypeHello {
		h.limiter.fail(ip)
		h.sendErr(conn, "bad_hello", "Handshake v1 invalide")
		return
	}
	var hello protocol.HelloPayload
	if err := json.Unmarshal(env.Payload, &hello); err != nil {
		h.limiter.fail(ip)
		h.sendErr(conn, "bad_hello", "Payload hello illisible")
		return
	}

	ag, err := h.ingest.AuthenticateAgent(r.Context(), &hello)
	if err != nil || ag == nil {
		h.limiter.fail(ip)
		h.sendErr(conn, "unauthorized", "Token d'agent invalide ou révoqué")
		return
	}
	h.limiter.reset(ip)

	connIDBytes := make([]byte, 8)
	_, _ = rand.Read(connIDBytes)
	connID := hex.EncodeToString(connIDBytes)

	var writeMu sync.Mutex
	sendRaw := func(raw []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteMessage(websocket.TextMessage, raw)
	}

	ackRaw, _ := protocol.EncodeEnvelope(protocol.TypeHelloAck, time.Now().Unix(), protocol.HelloAckPayload{
		AgentID:         ag.ID,
		Name:            ag.Name,
		PushIntervalSec: h.cfg.PushIntervalSec,
		ServerTime:      time.Now().Unix(),
	})
	if err := sendRaw(ackRaw); err != nil {
		return
	}

	h.state.RegisterSender(ag.ID, connID, sendRaw)
	var disconnectErr error
	idleTimeout := time.Duration(h.cfg.PushIntervalSec*4+30) * time.Second
	defer func() {
		// Ne traite la déconnexion que si aucune reconnexion plus récente n'a remplacé cette socket
		if !h.state.UnregisterSender(ag.ID, connID) {
			return
		}
		reasonCode, reasonText, rawErr := classifyDisconnectError(disconnectErr, idleTimeout)
		h.log.Info("agent disconnected", "agent_id", ag.ID, "name", ag.Name, "reason", reasonCode, "error", rawErr)
		h.ingest.HandleDisconnect(*ag, reasonCode, reasonText, rawErr)
		if h.osUpd != nil {
			cleanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			h.osUpd.OnAgentDisconnected(cleanCtx, ag.ID)
		}
	}()

	// Keepalive Ping/Pong : rafraîchit le deadline et maintient la socket ouverte derrière les reverse-proxies
	conn.SetPingHandler(func(appData string) error {
		_ = conn.SetReadDeadline(time.Now().Add(idleTimeout))
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(5*time.Second))
	})

	h.log.Info("agent connected", "agent_id", ag.ID, "name", ag.Name, "hostname", ag.Hostname)

	// 2) Boucle de réception des métriques & heartbeats
	for {
		_ = conn.SetReadDeadline(time.Now().Add(idleTimeout))
		_, msgBytes, err := conn.ReadMessage()
		if err != nil {
			disconnectErr = err
			return
		}
		var msg protocol.Envelope
		if err := json.Unmarshal(msgBytes, &msg); err != nil {
			continue
		}
		if err := protocol.ValidateEnvelope(&msg); err != nil {
			continue
		}
		switch msg.Type {
		case protocol.TypeMetrics:
			var mp protocol.MetricsPayload
			if err := json.Unmarshal(msg.Payload, &mp); err != nil {
				continue
			}
			if err := h.ingest.HandleMetrics(r.Context(), *ag, msg.TS, &mp); err != nil {
				h.log.Warn("ingest metrics failed", "agent_id", ag.ID, "error", err)
			}
		case protocol.TypeCommandLog:
			if h.osUpd != nil {
				var lp protocol.CommandLogPayload
				if err := json.Unmarshal(msg.Payload, &lp); err == nil {
					h.osUpd.HandleCommandLog(r.Context(), ag.ID, &lp)
				}
			}
		case protocol.TypeCommandResult:
			if h.osUpd != nil {
				var rp protocol.CommandResultPayload
				if err := json.Unmarshal(msg.Payload, &rp); err == nil {
					h.osUpd.HandleCommandResult(r.Context(), ag.ID, &rp)
				}
			}
		case protocol.TypeLogsResponse:
			if h.logs != nil {
				var lr protocol.LogsResponsePayload
				if err := json.Unmarshal(msg.Payload, &lr); err == nil {
					h.logs.HandleResponse(ag.ID, &lr)
				}
			}
		case protocol.TypeHeartbeat:
			// Le deadline a déjà été rafraîchi
		}
	}
}

func (h *WSAgentHandler) sendErr(conn *websocket.Conn, code, message string) {
	raw, err := protocol.EncodeEnvelope(protocol.TypeError, time.Now().Unix(), protocol.ErrorPayload{
		Code:    code,
		Message: message,
	})
	if err != nil {
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_ = conn.WriteMessage(websocket.TextMessage, raw)
}

func classifyDisconnectError(err error, idleTimeout time.Duration) (code, text, raw string) {
	if err == nil {
		return "clean_shutdown", "Fermeture normale de la connexion.", ""
	}
	raw = err.Error()
	if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
		return "clean_shutdown", "Arrêt propre de l'agent (redémarrage du conteneur ou du serveur).", raw
	}
	var netErr net.Error
	if errors.Is(err, os.ErrDeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return "idle_timeout", fmt.Sprintf("Timeout d'inactivité (aucune donnée reçue pendant %d s).", int(idleTimeout.Seconds())), raw
	}
	lower := strings.ToLower(raw)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		websocket.IsCloseError(err, websocket.CloseAbnormalClosure, websocket.CloseNoStatusReceived) ||
		strings.Contains(lower, "connection reset") || strings.Contains(lower, "broken pipe") || strings.Contains(lower, "eof") {
		return "network_drop", "Coupure réseau ou fermeture par un reverse-proxy intermédiaire.", raw
	}
	return "unknown", "Connexion interrompue de manière inattendue.", raw
}
