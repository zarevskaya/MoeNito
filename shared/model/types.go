package model

// DiskStat décrit l'utilisation d'une partition / point de montage.
type DiskStat struct {
	Mount   string  `json:"mount"`
	FS      string  `json:"fs"`
	Total   uint64  `json:"total"`
	Used    uint64  `json:"used"`
	UsedPct float64 `json:"used_pct"`
}

// SystemMetrics regroupe les métriques hôte collectées sur un nœud.
type SystemMetrics struct {
	CPUPct       float64    `json:"cpu_pct"`
	MemUsed      uint64     `json:"mem_used"`
	MemTotal     uint64     `json:"mem_total"`
	MemPct       float64    `json:"mem_pct"`
	SwapUsed     uint64     `json:"swap_used"`
	SwapTotal    uint64     `json:"swap_total"`
	Load1        float64    `json:"load_1"`
	Load5        float64    `json:"load_5"`
	Load15       float64    `json:"load_15"`
	UptimeSec    uint64     `json:"uptime_sec"`
	NetRxBps     float64    `json:"net_rx_bps"`
	NetTxBps     float64    `json:"net_tx_bps"`
	DiskReadBps  float64    `json:"disk_read_bps"`
	DiskWriteBps float64    `json:"disk_write_bps"`
	DiskUsedPct  float64    `json:"disk_used_pct"`
	Disks        []DiskStat `json:"disks,omitempty"`
}

// ContainerStat représente l'état instantané d'un conteneur Docker.
type ContainerStat struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Image     string  `json:"image"`
	State     string  `json:"state"`
	Status    string  `json:"status"`
	Health    string  `json:"health,omitempty"`
	CPUPct    float64 `json:"cpu_pct"`
	MemUsed   uint64  `json:"mem_used"`
	MemLimit  uint64  `json:"mem_limit"`
	NetRxBps  float64 `json:"net_rx_bps"`
	NetTxBps  float64 `json:"net_tx_bps"`
	StartedAt int64   `json:"started_at"`
}
