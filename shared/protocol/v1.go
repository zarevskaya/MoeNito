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
	TypeLogsRequest   = "logs_request"
	TypeLogsResponse  = "logs_response"
)

const (
	ActionOSCheck           = "os_check"
	ActionOSUpgrade         = "os_upgrade"
	ActionOSReboot          = "os_reboot"
	ActionOSAutoremove      = "os_autoremove"
	ActionFail2banConfigure = "fail2ban_configure"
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

// Fail2banConfigParams définit les paramètres validés pour configurer Fail2ban via moenito-updater.
type Fail2banConfigParams struct {
	Enabled   bool     `json:"enabled"`
	SSHPort   int      `json:"ssh_port,omitempty"`
	MaxRetry  int      `json:"maxretry,omitempty"`
	FindTime  int      `json:"findtime,omitempty"`
	BanTime   int      `json:"bantime,omitempty"`
	IgnoreLAN bool     `json:"ignore_lan"`
	IgnoreIPs []string `json:"ignore_ips,omitempty"`
}

// CommandPayload est envoyé par le Hub vers un Agent pour exécuter une action OS/sécurité en liste blanche.
type CommandPayload struct {
	JobID  string          `json:"job_id"`
	Action string          `json:"action"` // os_check | os_upgrade | os_reboot | os_autoremove | fail2ban_configure
	Params json.RawMessage `json:"params,omitempty"`
}

// CommandLogPayload transporte une ligne de log en streaming temps réel depuis l'Agent.
type CommandLogPayload struct {
	JobID string `json:"job_id"`
	Line  string `json:"line"`
}

// CommandResultPayload annonce la fin d'une commande et remonte l'état OS/sécurité rafraîchi.
type CommandResultPayload struct {
	JobID      string          `json:"job_id"`
	Status     string          `json:"status"` // ok | error
	Error      string          `json:"error,omitempty"`
	DurationMs int64           `json:"duration_ms"`
	OSUpdates  json.RawMessage `json:"os_updates,omitempty"`
	Security   json.RawMessage `json:"security,omitempty"`
}

// LogsRequestPayload demande à l'Agent la liste des sources ou les dernières lignes d'un log système.
type LogsRequestPayload struct {
	RequestID string `json:"request_id"`
	Action    string `json:"action"` // list | read
	SourceID  string `json:"source_id,omitempty"`
	Lines     int    `json:"lines,omitempty"`
	Level     string `json:"level,omitempty"` // "" | error | warn | info
	Query     string `json:"query,omitempty"`
}

// LogSource décrit une source de logs système disponible sur un serveur.
type LogSource struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"` // overview | system | security | packages | services
	Kind        string `json:"kind"`     // file | journal | aggregate
	Path        string `json:"path,omitempty"`
	Description string `json:"description,omitempty"`
	SizeBytes   int64  `json:"size_bytes,omitempty"`
	ModifiedAt  int64  `json:"modified_at,omitempty"`
}

// LogEntry représente une ligne de log structurée.
type LogEntry struct {
	Timestamp string `json:"ts,omitempty"`
	Level     string `json:"level"` // crit | err | warn | info | debug
	Service   string `json:"service,omitempty"`
	Source    string `json:"source,omitempty"`
	Message   string `json:"message"`
	Raw       string `json:"raw,omitempty"`
}

// LogsResponsePayload renvoie les sources détectées ou les entrées de log demandées.
type LogsResponsePayload struct {
	RequestID      string      `json:"request_id"`
	OK             bool        `json:"ok"`
	Error          string      `json:"error,omitempty"`
	JournalEnabled bool        `json:"journal_enabled,omitempty"`
	Sources        []LogSource `json:"sources,omitempty"`
	SourceID       string      `json:"source_id,omitempty"`
	Entries        []LogEntry  `json:"entries,omitempty"`
	TotalMatched   int         `json:"total_matched,omitempty"`
	Truncated      bool        `json:"truncated,omitempty"`
	CollectedAt    int64       `json:"collected_at,omitempty"`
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
