package protocol

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

var (
	ErrUnsupportedVersion = errors.New("unsupported protocol version")
	ErrInvalidType        = errors.New("invalid message type")
	ErrInvalidPayload     = errors.New("invalid payload")
)

func ValidateEnvelope(e *Envelope) error {
	if e == nil {
		return ErrInvalidPayload
	}
	if e.Version != VersionV1 {
		return fmt.Errorf("%w: %d", ErrUnsupportedVersion, e.Version)
	}
	switch e.Type {
	case TypeHello, TypeHelloAck, TypeMetrics, TypeHeartbeat, TypeError, TypeCommand, TypeCommandLog, TypeCommandResult, TypeLogsRequest, TypeLogsResponse:
	default:
		return fmt.Errorf("%w: %q", ErrInvalidType, e.Type)
	}
	if len(e.Payload) > MaxMessageBytes {
		return fmt.Errorf("%w: payload exceeds %d bytes", ErrInvalidPayload, MaxMessageBytes)
	}
	return nil
}

func ValidateHello(h *HelloPayload) error {
	if h == nil {
		return ErrInvalidPayload
	}
	if strings.TrimSpace(h.Token) == "" || len(h.Token) > 256 {
		return fmt.Errorf("%w: missing or invalid token", ErrInvalidPayload)
	}
	if len(h.Hostname) > 255 || len(h.OS) > 64 || len(h.Arch) > 32 || len(h.Kernel) > 128 {
		return fmt.Errorf("%w: host metadata too long", ErrInvalidPayload)
	}
	if h.CPUCores < 0 || h.CPUCores > 4096 {
		return fmt.Errorf("%w: invalid cpu_cores", ErrInvalidPayload)
	}
	if len(h.Capabilities) > 32 {
		return fmt.Errorf("%w: too many capabilities", ErrInvalidPayload)
	}
	return nil
}

func clampPct(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func sanitizeNonNeg(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return v
}

// ValidateAndSanitizeMetrics valide les bornes et nettoie les valeurs NaN/Inf.
func ValidateAndSanitizeMetrics(m *MetricsPayload) error {
	if m == nil {
		return ErrInvalidPayload
	}
	if len(m.System.Disks) > MaxDisks {
		return fmt.Errorf("%w: too many disks (%d)", ErrInvalidPayload, len(m.System.Disks))
	}
	if len(m.Containers) > MaxContainers {
		return fmt.Errorf("%w: too many containers (%d)", ErrInvalidPayload, len(m.Containers))
	}
	if len(m.Extensions) > MaxExtensions {
		return fmt.Errorf("%w: too many extensions (%d)", ErrInvalidPayload, len(m.Extensions))
	}

	s := &m.System
	s.CPUPct = clampPct(s.CPUPct)
	s.MemPct = clampPct(s.MemPct)
	s.DiskUsedPct = clampPct(s.DiskUsedPct)
	s.Load1 = sanitizeNonNeg(s.Load1)
	s.Load5 = sanitizeNonNeg(s.Load5)
	s.Load15 = sanitizeNonNeg(s.Load15)
	s.NetRxBps = sanitizeNonNeg(s.NetRxBps)
	s.NetTxBps = sanitizeNonNeg(s.NetTxBps)
	s.DiskReadBps = sanitizeNonNeg(s.DiskReadBps)
	s.DiskWriteBps = sanitizeNonNeg(s.DiskWriteBps)

	for i := range s.Disks {
		s.Disks[i].UsedPct = clampPct(s.Disks[i].UsedPct)
	}
	for i := range m.Containers {
		c := &m.Containers[i]
		c.CPUPct = sanitizeNonNeg(c.CPUPct)
		c.NetRxBps = sanitizeNonNeg(c.NetRxBps)
		c.NetTxBps = sanitizeNonNeg(c.NetTxBps)
		if len(c.ID) > 64 {
			c.ID = c.ID[:64]
		}
		if len(c.Name) > 255 {
			c.Name = c.Name[:255]
		}
		if len(c.Image) > 300 {
			c.Image = c.Image[:300]
		}
	}
	return nil
}
