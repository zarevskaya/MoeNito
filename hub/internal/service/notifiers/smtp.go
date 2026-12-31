package notifiers

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"moenito/hub/internal/domain"
)

// ValidateSMTPConfig vérifie les paramètres SMTP et bloque toute injection CRLF.
func ValidateSMTPConfig(cfg ChannelConfig) ([]string, error) {
	host := strings.TrimSpace(cfg.SMTPHost)
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " \t\r\n/\\") {
		return nil, errors.New("hôte SMTP invalide")
	}
	port := cfg.SMTPPort
	if port == 0 {
		port = 587
	}
	if port < 1 || port > 65535 {
		return nil, errors.New("port SMTP invalide (1-65535)")
	}
	if strings.ContainsAny(cfg.SMTPUser, "\r\n\x00") {
		return nil, errors.New("utilisateur SMTP invalide")
	}
	from := strings.TrimSpace(cfg.SMTPFrom)
	if from == "" || strings.ContainsAny(from, "\r\n\x00") {
		return nil, errors.New("adresse expéditeur SMTP (smtp_from) invalide")
	}
	fromAddr, err := mail.ParseAddress(from)
	if err != nil || fromAddr.Address == "" {
		return nil, errors.New("adresse expéditeur SMTP mal formée")
	}
	rawTo := strings.TrimSpace(cfg.SMTPTo)
	if rawTo == "" || strings.ContainsAny(rawTo, "\r\n\x00") {
		return nil, errors.New("destinataire(s) SMTP (smtp_to) requis")
	}
	parts := strings.Split(rawTo, ",")
	recipients := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		addr, err := mail.ParseAddress(p)
		if err != nil || addr.Address == "" {
			return nil, fmt.Errorf("adresse destinataire SMTP invalide : %s", p)
		}
		recipients = append(recipients, addr.Address)
	}
	if len(recipients) == 0 || len(recipients) > 10 {
		return nil, errors.New("indiquez entre 1 et 10 destinataires SMTP")
	}
	mode := strings.ToLower(strings.TrimSpace(cfg.SMTPTLS))
	if mode != "" && mode != "starttls" && mode != "tls" && mode != "none" {
		return nil, errors.New("mode TLS SMTP invalide (starttls, tls, none)")
	}
	return recipients, nil
}

func sanitizeMailHeader(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\x00", "")
	return strings.TrimSpace(s)
}

func buildSMTPMessage(from string, to []string, subject, body string) []byte {
	var b strings.Builder
	b.WriteString("From: " + sanitizeMailHeader(from) + "\r\n")
	b.WriteString("To: " + sanitizeMailHeader(strings.Join(to, ", ")) + "\r\n")
	b.WriteString("Subject: " + sanitizeMailHeader(subject) + "\r\n")
	b.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(body)
	b.WriteString("\r\n")
	return []byte(b.String())
}

func sendSMTPMail(cfg ChannelConfig, password string, ev domain.Event) error {
	recipients, err := ValidateSMTPConfig(cfg)
	if err != nil {
		return fmt.Errorf("SMTP : %w", err)
	}
	host := strings.TrimSpace(cfg.SMTPHost)
	port := cfg.SMTPPort
	if port == 0 {
		port = 587
	}
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	mode := strings.ToLower(strings.TrimSpace(cfg.SMTPTLS))
	if mode == "" {
		if port == 465 {
			mode = "tls"
		} else {
			mode = "starttls"
		}
	}

	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: host,
	}

	var client *smtp.Client
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if mode == "tls" {
		conn, err := tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
		if err != nil {
			return fmt.Errorf("connexion TLS SMTP échouée : %w", err)
		}
		client, err = smtp.NewClient(conn, host)
		if err != nil {
			_ = conn.Close()
			return fmt.Errorf("client SMTP TLS échoué : %w", err)
		}
	} else {
		conn, err := dialer.Dial("tcp", addr)
		if err != nil {
			return fmt.Errorf("connexion SMTP échouée : %w", err)
		}
		client, err = smtp.NewClient(conn, host)
		if err != nil {
			_ = conn.Close()
			return fmt.Errorf("client SMTP échoué : %w", err)
		}
		if mode == "starttls" {
			if ok, _ := client.Extension("STARTTLS"); !ok {
				_ = client.Close()
				return errors.New("le serveur SMTP ne supporte pas STARTTLS")
			}
			if err := client.StartTLS(tlsCfg); err != nil {
				_ = client.Close()
				return fmt.Errorf("STARTTLS SMTP échoué : %w", err)
			}
		}
	}
	defer client.Close()

	if user := strings.TrimSpace(cfg.SMTPUser); user != "" && strings.TrimSpace(password) != "" {
		auth := smtp.PlainAuth("", user, strings.TrimSpace(password), host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("authentification SMTP échouée : %w", err)
		}
	}

	fromParsed, _ := mail.ParseAddress(strings.TrimSpace(cfg.SMTPFrom))
	if err := client.Mail(fromParsed.Address); err != nil {
		return fmt.Errorf("SMTP MAIL FROM refusé : %w", err)
	}
	for _, rcpt := range recipients {
		if err := client.Rcpt(rcpt); err != nil {
			return fmt.Errorf("SMTP RCPT TO (%s) refusé : %w", rcpt, err)
		}
	}

	title := ev.Title
	if title == "" {
		title = "Notification MoeNito"
	}
	if ev.AgentName != "" && !strings.Contains(title, ev.AgentName) {
		title = fmt.Sprintf("[%s] %s", ev.AgentName, title)
	}
	body := fmt.Sprintf("%s\n\nSévérité : %s\nType : %s\nHorodatage : %s",
		ev.Message, ev.Severity, ev.Type, time.Unix(ev.Timestamp, 0).Format(time.RFC3339))

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP DATA refusé : %w", err)
	}
	if _, err := w.Write(buildSMTPMessage(cfg.SMTPFrom, recipients, title, body)); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}
