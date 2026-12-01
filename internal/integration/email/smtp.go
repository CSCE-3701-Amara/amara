package email

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

type SMTPConfig struct {
	Host     string
	Port     string
	Username string
	Password string
	From     string
	Timeout  time.Duration
}

type SMTPSender struct {
	config SMTPConfig
}

func NewSMTPSender(config SMTPConfig) (*SMTPSender, error) {
	for name, value := range map[string]string{
		"host": config.Host, "port": config.Port, "from": config.From,
	} {
		if strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("SMTP %s must not be empty", name)
		}
	}
	if strings.ContainsAny(config.From, "\r\n") {
		return nil, errors.New("SMTP from contains invalid characters")
	}
	if address, err := mail.ParseAddress(config.From); err != nil || address.Address != config.From {
		return nil, errors.New("SMTP from must be a valid email address")
	}
	if (config.Username == "") != (config.Password == "") {
		return nil, errors.New("SMTP username and password must be provided together")
	}
	if config.Timeout <= 0 {
		config.Timeout = 30 * time.Second
	}
	return &SMTPSender{config: config}, nil
}

func (s *SMTPSender) SendVerificationCode(ctx context.Context, recipient, code string) error {
	if !isVerificationCode(code) {
		return errors.New("verification code must contain only hexadecimal characters")
	}
	return s.send(ctx, recipient, buildVerificationMessage(code))
}

func (s *SMTPSender) SendLoginCode(ctx context.Context, recipient, code string) error {
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return errors.New("login code must contain six digits")
	}
	message := []byte(fmt.Sprintf("Subject: AMARA sign-in code\r\n\r\nYour AMARA sign-in code is: %s\r\nIt expires in 10 minutes.\r\n", code))
	return s.send(ctx, recipient, message)
}

// SendInterviewNotification sends a plain text scheduling message through the
// same configured SMTP relay used for account email. The subject is validated
// separately because it becomes an RFC 5322 header.
func (s *SMTPSender) SendInterviewNotification(ctx context.Context, recipient, subject, body string) error {
	plain := strings.TrimSpace(body)
	content := NotificationEmail{
		Eyebrow: "Interview update", Heading: subject,
		Intro: plain, ActionLabel: "Open interview details",
		ActionPath: "/candidate/applications",
	}
	return s.SendBrandedNotification(ctx, recipient, subject, content, "")
}

// SendBrandedNotification sends an accessible multipart email. Dynamic content
// is rendered by RenderNotificationEmail, which escapes every HTML value.
func (s *SMTPSender) SendBrandedNotification(ctx context.Context, recipient, subject string, content NotificationEmail, appURL string) error {
	subject = strings.TrimSpace(subject)
	if subject == "" || len(subject) > 180 || strings.ContainsAny(subject, "\r\n") {
		return errors.New("notification email subject is invalid")
	}
	htmlBody, textBody, err := RenderNotificationEmail(content, appURL)
	if err != nil {
		return err
	}
	message, err := buildAlternativeMessage(subject, textBody, htmlBody)
	if err != nil {
		return err
	}
	return s.send(ctx, recipient, message)
}

func (s *SMTPSender) SendManagedCredentialCode(ctx context.Context, recipient, code string, activation bool) error {
	if len(code) != 64 || !isVerificationCode(code) {
		return errors.New("invalid credential code")
	}
	message, err := buildManagedCredentialMessage(code, activation)
	if err != nil {
		return err
	}
	return s.send(ctx, recipient, message)
}

func buildAlternativeMessage(subject, textBody, htmlBody string) ([]byte, error) {
	if len(textBody) > 24<<10 || len(htmlBody) > 48<<10 {
		return nil, errors.New("notification email body is too large")
	}
	var message bytes.Buffer
	writer := multipart.NewWriter(&message)
	if err := writer.SetBoundary("amara-" + writer.Boundary()); err != nil {
		return nil, err
	}
	encodedSubject := mime.QEncoding.Encode("UTF-8", subject)
	if _, err := fmt.Fprintf(&message,
		"Subject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n",
		encodedSubject, writer.Boundary()); err != nil {
		return nil, err
	}
	for _, part := range []struct{ mediaType, body string }{
		{"text/plain; charset=UTF-8", textBody},
		{"text/html; charset=UTF-8", htmlBody},
	} {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Type", part.mediaType)
		header.Set("Content-Transfer-Encoding", "quoted-printable")
		body, err := writer.CreatePart(header)
		if err != nil {
			return nil, err
		}
		quoted := quotedprintable.NewWriter(body)
		if _, err := quoted.Write([]byte(strings.ReplaceAll(strings.ReplaceAll(part.body, "\r\n", "\n"), "\r", "\n"))); err != nil {
			return nil, err
		}
		if err := quoted.Close(); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return message.Bytes(), nil
}

func buildManagedCredentialMessage(code string, activation bool) ([]byte, error) {
	purpose := "password reset"
	instructions := "Enter this code at /reset-password to choose a new password."
	htmlInstructions := "Enter this code at <strong>/reset-password</strong> to choose a new password."
	if activation {
		purpose = "account activation"
		instructions = "Enter this code to activate your account and choose a password."
		htmlInstructions = "Enter this code to activate your account and choose a password."
	}
	escapedCode := html.EscapeString(code)
	plainText := fmt.Sprintf("Your AMARA %s code is:\r\n\r\n%s\r\n\r\n%s\r\nIt expires in 30 minutes.\r\n", purpose, code, instructions)
	htmlText := fmt.Sprintf(`<!doctype html>
<html lang="en">
  <body style="margin:0;background:#f4f1ed;color:#26211d;font-family:Arial,Helvetica,sans-serif;">
    <table role="presentation" width="100%%" cellspacing="0" cellpadding="0" style="background:#f4f1ed;padding:32px 12px;">
      <tr><td align="center">
        <table role="presentation" width="100%%" cellspacing="0" cellpadding="0" style="max-width:560px;background:#ffffff;border:1px solid #e8e1da;border-radius:12px;">
          <tr><td style="padding:32px;">
            <p style="margin:0 0 24px;color:#a55019;font-size:13px;font-weight:bold;letter-spacing:2px;">AMARA</p>
            <h1 style="margin:0 0 12px;font-size:24px;line-height:1.3;">Your %s code</h1>
            <p style="margin:0 0 24px;color:#5e5751;font-size:15px;line-height:1.6;">%s</p>
            <div style="padding:18px 12px;background:#faf6f1;border:1px solid #ead8c5;border-radius:8px;text-align:center;">
              <code style="display:inline-block;color:#30251d;font-family:monospace;font-size:20px;letter-spacing:2px;line-height:1.5;overflow-wrap:anywhere;-webkit-user-select:all;user-select:all;">%s</code>
            </div>
            <p style="margin:14px 0 0;color:#6b625b;font-size:13px;line-height:1.6;">Select the code to copy it. On a phone, tap and hold the code.</p>
            <p style="margin:24px 0 0;color:#6b625b;font-size:13px;line-height:1.6;">This code expires in 30 minutes. If you did not request it, you can ignore this email.</p>
          </td></tr>
        </table>
      </td></tr>
    </table>
  </body>
</html>`, purpose, htmlInstructions, escapedCode)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	plainPart, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {"text/plain; charset=UTF-8"},
		"Content-Transfer-Encoding": {"7bit"},
	})
	if err != nil {
		return nil, fmt.Errorf("create plain-text credential email part: %w", err)
	}
	if _, err := plainPart.Write([]byte(plainText)); err != nil {
		return nil, fmt.Errorf("write plain-text credential email part: %w", err)
	}
	htmlPart, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {"text/html; charset=UTF-8"},
		"Content-Transfer-Encoding": {"7bit"},
	})
	if err != nil {
		return nil, fmt.Errorf("create HTML credential email part: %w", err)
	}
	if _, err := htmlPart.Write([]byte(htmlText)); err != nil {
		return nil, fmt.Errorf("write HTML credential email part: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("finish credential email parts: %w", err)
	}
	message := fmt.Sprintf("Subject: AMARA %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n%s",
		purpose, writer.Boundary(), body.String())
	return []byte(message), nil
}

func (s *SMTPSender) send(ctx context.Context, recipient string, message []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	recipient = strings.TrimSpace(recipient)
	if recipient == "" {
		return errors.New("verification recipient must not be empty")
	}
	if strings.ContainsAny(recipient, "\r\n") {
		return errors.New("verification recipient contains invalid characters")
	}
	if address, err := mail.ParseAddress(recipient); err != nil || address.Address != recipient {
		return errors.New("verification recipient must be a valid email address")
	}
	address := net.JoinHostPort(s.config.Host, s.config.Port)
	dialer := net.Dialer{Timeout: s.config.Timeout}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("connect to SMTP relay: %w", err)
	}
	done := make(chan struct{})
	defer close(done)
	go closeOnContextCancellation(ctx, conn, done)
	if err := conn.SetDeadline(time.Now().Add(s.config.Timeout)); err != nil {
		_ = conn.Close()
		return fmt.Errorf("set SMTP deadline: %w", err)
	}
	client, err := smtp.NewClient(conn, s.config.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("create SMTP client: %w", err)
	}
	defer client.Close()
	if err := client.Hello(s.config.Host); err != nil {
		return fmt.Errorf("SMTP hello: %w", err)
	}
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return errors.New("SMTP relay does not advertise STARTTLS")
	}
	if err := client.StartTLS(&tls.Config{
		ServerName: s.config.Host,
		MinVersion: tls.VersionTLS12,
	}); err != nil {
		return fmt.Errorf("start SMTP TLS: %w", err)
	}
	if state, ok := client.TLSConnectionState(); !ok || !state.HandshakeComplete {
		return errors.New("SMTP TLS handshake was not completed")
	}
	if s.config.Username != "" {
		auth := smtp.PlainAuth("", s.config.Username, s.config.Password, s.config.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("authenticate with SMTP relay: %w", err)
		}
	}
	if err := client.Mail(s.config.From); err != nil {
		return fmt.Errorf("set SMTP sender: %w", err)
	}
	if err := client.Rcpt(recipient); err != nil {
		return fmt.Errorf("set SMTP recipient: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("start SMTP message: %w", err)
	}
	headers := buildSMTPHeaders(&mail.Address{Address: s.config.From}, time.Now())
	if _, err := io.WriteString(writer, headers); err != nil {
		return fmt.Errorf("write SMTP headers: %w", err)
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return fmt.Errorf("write SMTP message: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("finish SMTP message: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("close SMTP session: %w", err)
	}
	return nil
}

func buildSMTPHeaders(from *mail.Address, date time.Time) string {
	// Delivery uses the validated SMTP envelope recipient. Keep request data
	// out of DATA headers; the empty group is a valid RFC 5322 To value.
	return fmt.Sprintf("From: %s\r\nTo: undisclosed-recipients:;\r\nDate: %s\r\n",
		from.String(), date.Format(time.RFC1123Z))
}

func closeOnContextCancellation(ctx context.Context, conn net.Conn, done <-chan struct{}) {
	select {
	case <-ctx.Done():
		_ = conn.Close()
	case <-done:
	}
}

func isVerificationCode(code string) bool {
	if code == "" {
		return false
	}
	for _, character := range code {
		if !((character >= '0' && character <= '9') ||
			(character >= 'a' && character <= 'f') ||
			(character >= 'A' && character <= 'F')) {
			return false
		}
	}
	return true
}

func buildVerificationMessage(code string) []byte {
	return []byte(fmt.Sprintf(
		"Subject: AMARA email verification\r\n\r\nYour AMARA verification code is: %s\r\n",
		html.EscapeString(code),
	))
}
