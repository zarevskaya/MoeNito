package protocol

import (
	"encoding/json"

	"moenito/shared/model"
)

const (
	VersionV1       = 1
	MaxMessageBytes = 1 << 20 // 1 MiB max par message WSS
	MaxContainers   = 512
	MaxDisks        = 64
	MaxExtensions   = 32
)

const (
	TypeHello         = "hello"
	TypeHelloAck      = "hello_ack"
	TypeMetrics       = "metrics"
	TypeHeartbeat     = "heartbeat"
	TypeError         = "error"
	TypeCommand       = "command"
	TypeCommandLog    = "command_log"
	TypeCommandResult = "command_result"
)

const (
	ActionOSCheck      = "os_check"
	ActionOSUpgrade    = "os_upgrade"
	ActionOSReboot     = "os_reboot"
	ActionOSAutoremove = "os_autoremove"
)

// Envelope est le format générique versionné échangé sur WSS entre Agent et Hub.
type Envelope struct {
	Version int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id,omitempty"`
	TS      int64           `json:"ts"`
	Payload json.RawMessage `json:"payload"`
}

// HelloPayload est envoyé par l'Agent dès l'ouverture de la connexion WSS.
type HelloPayload struct {
	Token        string   `json:"token"`
	AgentVersion string   `json:"agent_version"`
	Hostname     string   `json:"hostname"`
	OS           string   `json:"os"`
	Arch         string   `json:"arch"`
	Kernel       string   `json:"kernel"`
	CPUCores     int      `json:"cpu_cores"`
	MemTotal     uint64   `json:"mem_total"`
	Capabilities []string `json:"capabilities"`
}

// HelloAckPayload est renvoyé par le Hub après validation du token.
type HelloAckPayload struct {
	AgentID         string `json:"agent_id"`
	Name            string `json:"name"`
	PushIntervalSec int    `json:"push_interval_sec"`
	ServerTime      int64  `json:"server_time"`
}

// MetricsPayload transporte les métriques système, les conteneurs et les futures extensions.
type MetricsPayload struct {
	System     model.SystemMetrics        `json:"system"`
	Containers []model.ContainerStat      `json:"containers,omitempty"`
	Extensions map[string]json.RawMessage `json:"extensions,omitempty"`
}

// ErrorPayload transporte une erreur protocolaire lisible.
type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// CommandPayload est envoyé par le Hub vers un Agent pour exécuter une action OS en liste blanche.
type CommandPayload struct {
	JobID  string `json:"job_id"`
	Action string `json:"action"` // os_check | os_upgrade | os_reboot
}

// CommandLogPayload transporte une ligne de log en streaming temps réel depuis l'Agent.
type CommandLogPayload struct {
	JobID string `json:"job_id"`
	Line  string `json:"line"`
}

// CommandResultPayload annonce la fin d'une commande et remonte l'état OS rafraîchi.
type CommandResultPayload struct {
	JobID      string          `json:"job_id"`
	Status     string          `json:"status"` // ok | error
	Error      string          `json:"error,omitempty"`
	DurationMs int64           `json:"duration_ms"`
	OSUpdates  json.RawMessage `json:"os_updates,omitempty"`
}

// EncodeEnvelope sérialise une enveloppe versionnée v1.
func EncodeEnvelope(msgType string, ts int64, payload any) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return json.Marshal(Envelope{
		Version: VersionV1,
		Type:    msgType,
		TS:      ts,
		Payload: raw,
	})
}
