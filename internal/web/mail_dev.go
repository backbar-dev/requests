//go:build dev

package web

import (
	"errors"
	"io"
	"mime"
	"net/mail"
	"strings"
)

const demoMail = true

// Only the subject and plain text are imported. The ordinary request form
// supplies the attempt key and the normal Requests handler owns the write.
func readLetter(raw string) (string, string, error) {
	invalid := errors.New("Use a plain-text email with a Subject line and a blank line before the message.")
	m, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil || len(m.Header["Subject"]) != 1 {
		return "", "", invalid
	}
	if typ := m.Header.Get("Content-Type"); typ != "" {
		mt, params, err := mime.ParseMediaType(typ)
		if err != nil || mt != "text/plain" || (params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8")) {
			return "", "", invalid
		}
	}
	switch strings.ToLower(m.Header.Get("Content-Transfer-Encoding")) {
	case "", "7bit", "8bit":
	default:
		return "", "", invalid
	}
	if m.Header.Get("Content-Disposition") != "" {
		return "", "", invalid
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if err != nil {
		return "", "", invalid
	}
	body, err := io.ReadAll(m.Body)
	if err != nil {
		return "", "", invalid
	}
	return strings.TrimSpace(subject), strings.TrimSpace(strings.ReplaceAll(string(body), "\r\n", "\n")), nil
}
