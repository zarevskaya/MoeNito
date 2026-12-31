-- Sondes multi-protocoles (HTTP, TCP, ICMP, DNS), mot-clé et en-têtes HTTP chiffrés
ALTER TABLE http_probes ADD COLUMN kind TEXT NOT NULL DEFAULT 'http';
ALTER TABLE http_probes ADD COLUMN keyword TEXT NOT NULL DEFAULT '';
ALTER TABLE http_probes ADD COLUMN dns_record_type TEXT NOT NULL DEFAULT 'A';
ALTER TABLE http_probes ADD COLUMN headers_enc TEXT NOT NULL DEFAULT '';
ALTER TABLE http_probes ADD COLUMN headers_keys TEXT NOT NULL DEFAULT '[]';
