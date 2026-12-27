package collector

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"moenito/shared/protocol"
)

func TestParseLogLineFormats(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantLvl string
		wantSvc string
	}{
		{
			name:    "rfc5424 sshd error",
			raw:     "2026-12-27T13:30:01.123456+01:00 prod-01 sshd[1245]: Failed password for invalid user admin from 1.2.3.4 port 5522 ssh2",
			wantLvl: "err",
			wantSvc: "sshd",
		},
		{
			name:    "classic syslog kernel warning",
			raw:     "Dec 27 13:30:01 prod-01 kernel: [1234.56] EXT4-fs warning (device sda1): mounting unchecked fs",
			wantLvl: "warn",
			wantSvc: "kernel",
		},
		{
			name:    "fail2ban ban notice",
			raw:     "2026-12-27 13:30:01,123 fail2ban.actions [456]: NOTICE [sshd] Ban 203.0.113.42",
			wantLvl: "warn",
			wantSvc: "fail2ban.actions",
		},
		{
			name:    "nginx error",
			raw:     "2026/12/27 13:30:01 [error] 99#99: *42 connect() failed (111: Connection refused)",
			wantLvl: "err",
			wantSvc: "nginx",
		},
		{
			name:    "oom critical",
			raw:     "2026-12-27T13:31:00+01:00 prod-01 kernel: Out of memory: Killed process 8812 (java)",
			wantLvl: "crit",
			wantSvc: "kernel",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseLogLine(tc.raw, "default")
			if got.Level != tc.wantLvl {
				t.Errorf("level = %q, want %q", got.Level, tc.wantLvl)
			}
			if got.Service != tc.wantSvc {
				t.Errorf("service = %q, want %q", got.Service, tc.wantSvc)
			}
			if got.Timestamp == "" {
				t.Errorf("expected non-empty timestamp")
			}
		})
	}
}

func TestLogsCollectorDiscoverAndRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "syslog"), []byte(
		"2026-12-27T13:00:00+01:00 srv systemd[1]: Started MoeNito Agent.\n"+
			"2026-12-27T13:01:00+01:00 srv sshd[42]: Failed password for root from 10.0.0.5\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "auth.log"), []byte(
		"2026-12-27T13:02:00+01:00 srv sudo[99]: pam_unix(sudo:session): session opened for user root\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	col := NewLogsCollectorWithRoot(dir, nil)
	listResp := col.HandleRequest(context.Background(), protocol.LogsRequestPayload{
		RequestID: "req-1",
		Action:    "list",
	})
	if !listResp.OK {
		t.Fatalf("list failed: %s", listResp.Error)
	}
	// Expect overview:errors + syslog + auth.log
	if len(listResp.Sources) != 3 {
		t.Fatalf("expected 3 sources, got %d: %+v", len(listResp.Sources), listResp.Sources)
	}

	readResp := col.HandleRequest(context.Background(), protocol.LogsRequestPayload{
		RequestID: "req-2",
		Action:    "read",
		SourceID:  "file:syslog",
		Lines:     50,
		Level:     "error",
	})
	if !readResp.OK {
		t.Fatalf("read failed: %s", readResp.Error)
	}
	if len(readResp.Entries) != 1 || readResp.Entries[0].Service != "sshd" {
		t.Fatalf("unexpected filtered entries: %+v", readResp.Entries)
	}

	ovResp := col.HandleRequest(context.Background(), protocol.LogsRequestPayload{
		RequestID: "req-3",
		Action:    "read",
		SourceID:  "overview:errors",
		Lines:     50,
	})
	if !ovResp.OK || len(ovResp.Entries) != 1 {
		t.Fatalf("unexpected overview entries: ok=%v entries=%+v", ovResp.OK, ovResp.Entries)
	}
}
