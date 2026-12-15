package main

import (
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"

	pkgplugins "github.com/goharbormaster/harbormaster/pkg/plugins"
	"github.com/hashicorp/go-plugin"
)

// EmailBarrelman delivers alerts over SMTP (STARTTLS when useTLS is
// not "false"). Connection fields (Settings → Barrelmen): host,
// port, from, to (comma-separated), username/password (optional),
// useTLS.
type EmailBarrelman struct {
	host     string
	port     int
	username string
	password string
	from     string
	to       []string
	useTLS   bool
}

func (e *EmailBarrelman) GetSchema() ([]pkgplugins.ConnFieldSchema, error) {
	return []pkgplugins.ConnFieldSchema{
		{Key: "host", Hint: "SMTP server hostname, e.g. smtp.example.com.", Label: "SMTP host", Labels: map[string]string{"en": "SMTP host"}, Type: "text", Required: true},
		{Key: "port", Hint: "SMTP submission port (587 for STARTTLS, 465 for implicit TLS).", Label: "SMTP port", Labels: map[string]string{"en": "SMTP port"}, Type: "number", Placeholder: "587", Default: "587"},
		{Key: "username", Hint: "SMTP login username (leave empty for anonymous relay).", Label: "Username (optional)", Labels: map[string]string{"en": "Username (optional)"}, Type: "text"},
		{Key: "password", Hint: "SMTP password (stored write-only).", Label: "Password (optional)", Labels: map[string]string{"en": "Password (optional)"}, Type: "password"},
		{Key: "from", Hint: "Envelope sender address shown in the From header.", Label: "From address", Labels: map[string]string{"en": "From address"}, Type: "text", Required: true, Placeholder: "alerts@example.com"},
		{Key: "to", Hint: "Recipient addresses, comma-separated (e.g. ops@example.com, oncall@example.com).", Label: "To addresses (comma-separated)", Labels: map[string]string{"en": "To addresses (comma-separated)"}, Type: "text", Required: true, Placeholder: "ops@example.com, oncall@example.com"},
		{Key: "useTLS", Hint: "Use STARTTLS to upgrade the connection when the server offers it.", Label: "Use STARTTLS", Labels: map[string]string{"en": "Use STARTTLS"}, Type: "select", Default: "true", Options: []string{"true", "false"}},
	}, nil
}

func (e *EmailBarrelman) Init(config map[string]string) error {
	e.host = strings.TrimSpace(config["host"])
	e.username = strings.TrimSpace(config["username"])
	e.password = config["password"]
	e.from = strings.TrimSpace(config["from"])
	e.useTLS = config["useTLS"] != "false"
	e.port = 587
	if raw := strings.TrimSpace(config["port"]); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("email barrelman: invalid port %q", raw)
		}
		e.port = n
	}
	e.to = nil
	for _, rcpt := range strings.Split(config["to"], ",") {
		if rcpt = strings.TrimSpace(rcpt); rcpt != "" {
			e.to = append(e.to, rcpt)
		}
	}
	return nil
}

func (e *EmailBarrelman) Notify(alert pkgplugins.Alert) error {
	if e.host == "" || e.from == "" || len(e.to) == 0 {
		return fmt.Errorf("email barrelman: host, from, and at least one to address are required")
	}
	addr := net.JoinHostPort(e.host, strconv.Itoa(e.port))
	conn, err := net.DialTimeout("tcp", addr, 30*time.Second)
	if err != nil {
		return fmt.Errorf("email barrelman dial %s: %w", addr, err)
	}
	client, err := smtp.NewClient(conn, e.host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("email barrelman connect %s: %w", addr, err)
	}
	defer client.Close()

	if e.useTLS {
		if err := client.StartTLS(&tls.Config{ServerName: e.host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("email barrelman STARTTLS: %w", err)
		}
	}
	if e.username != "" {
		if err := client.Auth(smtp.PlainAuth("", e.username, e.password, e.host)); err != nil {
			return fmt.Errorf("email barrelman auth: %w", err)
		}
	}
	if err := client.Mail(e.from); err != nil {
		return fmt.Errorf("email barrelman mail from: %w", err)
	}
	for _, rcpt := range e.to {
		if err := client.Rcpt(rcpt); err != nil {
			return fmt.Errorf("email barrelman rcpt %s: %w", rcpt, err)
		}
	}
	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("email barrelman data: %w", err)
	}
	subject := fmt.Sprintf("[%s] %s", strings.ToUpper(alert.Severity), alert.Title)
	var body strings.Builder
	if alert.Body != "" {
		body.WriteString(alert.Body)
		body.WriteString("\n\n")
	}
	if alert.ClusterName != "" {
		fmt.Fprintf(&body, "Cluster: %s (%s)\n", alert.ClusterName, alert.ClusterID)
	}
	if alert.JobID != "" {
		fmt.Fprintf(&body, "Job: %s %s\n", alert.Action, alert.JobID)
	}
	fmt.Fprintf(&body, "Event: %s\nTime: %s\n", alert.Event, alert.Timestamp.Format(time.RFC3339))
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nContent-Type: text/plain; charset=UTF-8\r\nMIME-Version: 1.0\r\n\r\n%s",
		e.from, strings.Join(e.to, ", "), subject, time.Now().Format(time.RFC1123Z), body.String())
	if _, err := wc.Write([]byte(msg)); err != nil {
		return fmt.Errorf("email barrelman write: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("email barrelman close data: %w", err)
	}
	return client.Quit()
}

// pluginLoggerHandler renders JSON log lines in the hclog shape the
// go-plugin host expects (@message/@level keys, lowercase level).
func pluginLoggerHandler() slog.Handler {
	return slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelDebug,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			switch a.Key {
			case slog.MessageKey:
				a.Key = "@message"
			case slog.LevelKey:
				a.Key = "@level"
				a.Value = slog.StringValue(strings.ToLower(a.Value.String()))
			}
			return a
		},
	})
}

func main() {
	slog.SetDefault(slog.New(pluginLoggerHandler()))
	plugin.Serve(&plugin.ServeConfig{
		HandshakeConfig: pkgplugins.Handshake,
		Plugins: map[string]plugin.Plugin{
			pkgplugins.AlerterPluginName: &pkgplugins.AlerterPlugin{Impl: &EmailBarrelman{}},
		},
	})
}
