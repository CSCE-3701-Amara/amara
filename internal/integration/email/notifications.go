package email

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"strings"
)

// NotificationEmail is the presentation data shared by transactional emails.
// It intentionally contains plain strings only; rendering owns all HTML
// escaping and URL validation.
type NotificationEmail struct {
	Eyebrow     string
	Heading     string
	Intro       string
	FactLabel   string
	FactValue   string
	Detail      string
	Quote       string
	ActionLabel string
	ActionPath  string
}

// RenderNotificationEmail creates a responsive AMARA email and a readable
// plain-text alternative. The layout uses inline styles and tables for broad
// mail-client support and does not load remote assets.
func RenderNotificationEmail(content NotificationEmail, appURL string) (string, string, error) {
	content.Eyebrow = strings.TrimSpace(content.Eyebrow)
	content.Heading = strings.TrimSpace(content.Heading)
	content.Intro = strings.TrimSpace(content.Intro)
	content.FactLabel = strings.TrimSpace(content.FactLabel)
	content.FactValue = strings.TrimSpace(content.FactValue)
	content.Detail = strings.TrimSpace(content.Detail)
	content.Quote = strings.TrimSpace(content.Quote)
	content.ActionLabel = strings.TrimSpace(content.ActionLabel)
	if content.Heading == "" || len(content.Heading) > 180 || len(content.Intro) > 4000 || len([]rune(content.Quote)) > 5000 {
		return "", "", errors.New("notification email content is invalid")
	}
	actionURL, err := notificationActionURL(appURL, content.ActionPath)
	if err != nil {
		return "", "", err
	}
	if content.Eyebrow == "" {
		content.Eyebrow = "A note from AMARA"
	}
	if content.ActionLabel == "" {
		content.ActionLabel = "Open in AMARA"
	}
	var plain strings.Builder
	fmt.Fprintf(&plain, "AMARA · %s\n\n%s\n", content.Eyebrow, content.Heading)
	if content.Intro != "" {
		fmt.Fprintf(&plain, "\n%s\n", content.Intro)
	}
	if content.FactLabel != "" && content.FactValue != "" {
		fmt.Fprintf(&plain, "\n%s\n%s\n", content.FactLabel, content.FactValue)
	}
	if content.Detail != "" {
		fmt.Fprintf(&plain, "\n%s\n", content.Detail)
	}
	if content.Quote != "" {
		fmt.Fprintf(&plain, "\nApproved feedback\n“%s”\n", content.Quote)
	}
	if actionURL != "" {
		fmt.Fprintf(&plain, "\n%s: %s\n", content.ActionLabel, actionURL)
	}
	plain.WriteString("\nYou received this message because it relates to activity in your AMARA workspace.\n")

	var fact, detail, quote, cta string
	if content.FactLabel != "" && content.FactValue != "" {
		fact = fmt.Sprintf(`<tr><td style="padding:0 0 18px"><table role="presentation" width="100%%" cellspacing="0" cellpadding="0" style="border-collapse:separate;background:#f8f6f1;border:1px solid #e8e1d6;border-radius:12px"><tr><td style="padding:18px 20px"><div style="font:600 11px/1.4 Arial,sans-serif;letter-spacing:.08em;text-transform:uppercase;color:#6c695f">%s</div><div style="padding-top:7px;font:700 18px/1.4 Arial,sans-serif;color:#28251f">%s</div></td></tr></table></td></tr>`, html.EscapeString(content.FactLabel), html.EscapeString(content.FactValue))
	}
	if content.Detail != "" {
		detail = fmt.Sprintf(`<tr><td style="padding:0 0 20px;font:14px/1.7 Arial,sans-serif;color:#5f5b52">%s</td></tr>`, html.EscapeString(content.Detail))
	}
	if content.Quote != "" {
		quote = fmt.Sprintf(`<tr><td style="padding:0 0 20px"><table role="presentation" width="100%%" cellspacing="0" cellpadding="0" style="border-collapse:separate;background:#f8f6f1;border:1px solid #e8e1d6;border-left:4px solid #356b2b;border-radius:10px"><tr><td style="padding:17px 18px"><div style="padding-bottom:8px;font:600 11px/1.4 Arial,sans-serif;letter-spacing:.08em;text-transform:uppercase;color:#6c695f">Approved feedback</div><div style="white-space:pre-wrap;font:15px/1.7 Arial,sans-serif;color:#28251f">%s</div></td></tr></table></td></tr>`, html.EscapeString(content.Quote))
	}
	if actionURL != "" {
		cta = fmt.Sprintf(`<tr><td style="padding:0 0 8px"><table role="presentation" cellspacing="0" cellpadding="0"><tr><td bgcolor="#356b2b" style="border-radius:8px"><a href="%s" style="display:inline-block;padding:13px 20px;border:1px solid #356b2b;border-radius:8px;color:#ffffff;text-decoration:none;font:700 14px/1 Arial,sans-serif">%s</a></td></tr></table></td></tr>`, html.EscapeString(actionURL), html.EscapeString(content.ActionLabel))
	}
	markup := fmt.Sprintf(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light"><title>%s</title></head><body style="margin:0;padding:0;background:#f3f0e9"><table role="presentation" width="100%%" cellspacing="0" cellpadding="0" style="border-collapse:collapse;background:#f3f0e9"><tr><td align="center" style="padding:32px 16px"><table role="presentation" width="600" cellspacing="0" cellpadding="0" style="width:100%%;max-width:600px;border-collapse:separate;background:#ffffff;border:1px solid #e6dfd4;border-radius:16px;overflow:hidden"><tr><td style="height:6px;background:#e88947;font-size:0;line-height:0">&nbsp;</td></tr><tr><td style="padding:25px 32px 20px;border-bottom:1px solid #eee9e1"><table role="presentation" width="100%%" cellspacing="0" cellpadding="0"><tr><td style="font:800 21px/1 Arial,sans-serif;letter-spacing:-.04em;color:#2e6125">amara</td><td align="right" style="font:12px/1.4 Arial,sans-serif;color:#777166">Skills-first recruitment</td></tr></table></td></tr><tr><td style="padding:30px 32px 18px"><div style="font:600 12px/1.4 Arial,sans-serif;color:#a6552b">%s</div><h1 style="margin:10px 0 12px;font:700 25px/1.25 Arial,sans-serif;letter-spacing:-.02em;color:#28251f">%s</h1><p style="margin:0 0 22px;font:15px/1.7 Arial,sans-serif;color:#5f5b52">%s</p><table role="presentation" width="100%%" cellspacing="0" cellpadding="0" style="border-collapse:collapse">%s%s%s%s</table></td></tr><tr><td style="padding:15px 32px 23px;border-top:1px solid #eee9e1;font:12px/1.6 Arial,sans-serif;color:#858074">This message relates to activity in your AMARA workspace.<br><span style="color:#a29b8d">Built in Egypt · Skills-first recruitment</span></td></tr></table></td></tr></table></body></html>`, html.EscapeString(content.Heading), html.EscapeString(content.Eyebrow), html.EscapeString(content.Heading), html.EscapeString(content.Intro), fact, detail, quote, cta)
	return markup, strings.TrimSpace(plain.String()), nil
}

// ValidateNotificationAppURL ensures notification emails can use a trusted
// application base URL before the worker starts claiming deliveries.
func ValidateNotificationAppURL(appURL string) error {
	base := strings.TrimRight(strings.TrimSpace(appURL), "/")
	if base == "" {
		return errors.New("notification application URL is required")
	}
	return validateNotificationBaseURL(base)
}

func notificationActionURL(appURL, actionPath string) (string, error) {
	if actionPath == "" {
		return "", nil
	}
	if !strings.HasPrefix(actionPath, "/") || strings.HasPrefix(actionPath, "//") || strings.ContainsAny(actionPath, "\r\n\\") {
		return "", errors.New("notification action path must be a local path")
	}
	parsedPath, err := url.Parse(actionPath)
	if err != nil || parsedPath.IsAbs() || parsedPath.Host != "" {
		return "", errors.New("notification action path must be a local path")
	}
	base := strings.TrimRight(strings.TrimSpace(appURL), "/")
	if base == "" {
		return "", nil
	}
	if err := validateNotificationBaseURL(base); err != nil {
		return "", err
	}
	return base + actionPath, nil
}

func validateNotificationBaseURL(base string) error {
	parsedBase, err := url.Parse(base)
	if err != nil || (parsedBase.Scheme != "http" && parsedBase.Scheme != "https") || parsedBase.Host == "" || parsedBase.User != nil || parsedBase.RawQuery != "" || parsedBase.Fragment != "" {
		return errors.New("notification application URL must be an HTTP(S) base URL")
	}
	return nil
}
