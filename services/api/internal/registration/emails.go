package registration

import (
	"strings"
	"time"
)

// Email templates. The first message to an address that has not been
// verified yet (verify, account-exists) contains no applicant-supplied text,
// so the form cannot be used to send someone else arbitrary content.

func sanitizeSubject(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
	if len(s) > 120 {
		s = s[:120]
	}
	return strings.TrimSpace(s)
}

// VerifyEmail asks the applicant to confirm their address.
func VerifyEmail(link string, expires time.Time) (string, string) {
	subject := "Confirm your email to finish your Syntropy application"
	body := "Hello,\n\n" +
		"We received an application to register a company on Syntropy with this email address.\n\n" +
		"Confirm your email here (the link works once and expires " + expires.UTC().Format("2 Jan 2006 15:04 MST") + "):\n" +
		link + "\n\n" +
		"After you confirm, our team reviews the application, usually within one business day.\n\n" +
		"If you did not apply, ignore this email. Unconfirmed applications are deleted after 30 days.\n"
	return subject, body
}

// AccountExistsEmail is sent instead of a verification link when the address
// already has an account, so the form never reveals that in the browser.
func AccountExistsEmail(loginURL string) (string, string) {
	subject := "You already have a Syntropy account"
	body := "Hello,\n\n" +
		"Someone tried to register a new company on Syntropy with this email address, which already has an account.\n\n" +
		"Sign in here: " + loginURL + "\n\n" +
		"If you forgot your password, ask your organization owner or Syntropy support for a reset link. " +
		"If this was not you, you can ignore this email.\n"
	return subject, body
}

// ReceivedEmail confirms a verified application is in the review queue.
func ReceivedEmail() (string, string) {
	subject := "We received your Syntropy application"
	body := "Hello,\n\n" +
		"Thanks for confirming your email. Your application to register your company on Syntropy is now with our team.\n\n" +
		"We usually reply within one business day. If it is approved, you will get a separate email with a link to set your password.\n"
	return subject, body
}

// RejectedEmail tells the applicant the outcome. The internal reason is only
// included when the reviewer chose to share it.
func RejectedEmail(company, sharedReason string) (string, string) {
	subject := sanitizeSubject("Your Syntropy application for " + company)
	body := "Hello,\n\n" +
		"Thank you for your interest in Syntropy. We are not able to approve the application for " + company + " at this time.\n\n"
	if r := strings.TrimSpace(sharedReason); r != "" {
		body += "Note from our team: " + r + "\n\n"
	}
	body += "If you think this is a mistake, or your situation changes, you are welcome to apply again.\n"
	return subject, body
}
