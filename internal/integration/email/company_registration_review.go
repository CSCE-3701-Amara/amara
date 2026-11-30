package email

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/quotedprintable"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

func (s *SMTPSender) SendCompanyRegistrationReview(ctx context.Context, recipient, decision, reason string) error {
	var subject, body string
	switch decision {
	case domain.ApproveCompanyRegistration:
		subject = "AMARA company registration approved"
		body = "Your company registration has been approved. Sign in with your submitted email and password, then enter the one-time code sent to your email address."
	case domain.RejectCompanyRegistration:
		subject = "AMARA company registration rejected"
		body = "Your company registration was rejected."
	case domain.RequestCompanyInformation:
		subject = "AMARA company registration requires more information"
		body = "Your company registration remains pending. The reviewer needs the information below."
	default:
		return errors.New("unsupported company registration review decision")
	}

	var message bytes.Buffer
	fmt.Fprintf(&message, "Subject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", subject)
	encoded := quotedprintable.NewWriter(&message)
	if _, err := fmt.Fprintf(encoded, "%s\r\n\r\nReviewer message\r\n%s\r\n", body, reason); err != nil {
		return err
	}
	if err := encoded.Close(); err != nil {
		return err
	}
	return s.send(ctx, recipient, message.Bytes())
}
