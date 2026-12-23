package domain

type EventType string

const (
	EventAlertTriggered EventType = "alert.triggered"
	EventAlertResolved  EventType = "alert.resolved"
	EventAgentOnline    EventType = "agent.online"
	EventAgentOffline   EventType = "agent.offline"
)

type Event struct {
	Type      EventType `json:"type"`
	Severity  string    `json:"severity"` // info | warning | critical
	AgentID   string    `json:"agent_id"`
	AgentName string    `json:"agent_name"`
	RuleID    *string   `json:"rule_id,omitempty"`
	Metric    string    `json:"metric,omitempty"`
	Value     float64   `json:"value,omitempty"`
	Threshold float64   `json:"threshold,omitempty"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	Timestamp int64     `json:"ts"`
}
