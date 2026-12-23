package protocol

import (
	"math"
	"testing"

	"moenito/shared/model"
)

func TestValidateEnvelope(t *testing.T) {
	if err := ValidateEnvelope(&Envelope{Version: VersionV1, Type: TypeMetrics}); err != nil {
		t.Fatalf("expected valid envelope, got %v", err)
	}
	if err := ValidateEnvelope(&Envelope{Version: 99, Type: TypeMetrics}); err == nil {
		t.Fatalf("expected error for unsupported version")
	}
	if err := ValidateEnvelope(&Envelope{Version: VersionV1, Type: "unknown"}); err == nil {
		t.Fatalf("expected error for unknown type")
	}
}

func TestValidateAndSanitizeMetrics(t *testing.T) {
	m := &MetricsPayload{
		System: model.SystemMetrics{
			CPUPct:      142.5,
			MemPct:      math.NaN(),
			NetRxBps:    -10,
			DiskUsedPct: 88.2,
		},
	}
	if err := ValidateAndSanitizeMetrics(m); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.System.CPUPct != 100 || m.System.MemPct != 0 || m.System.NetRxBps != 0 {
		t.Fatalf("unexpected sanitized values: %+v", m.System)
	}
}
