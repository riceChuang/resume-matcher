package gmail

import (
	"context"
	"fmt"
	"log"
	"strings"

	gm "google.golang.org/api/gmail/v1"
)

// ParsedEmail holds the extracted content from a Gmail message.
type ParsedEmail struct {
	MessageID   string
	Subject     string
	From        string
	To          string
	Date        string
	Body        string
	HTMLBody    string
	Attachments []Attachment
}

// Attachment represents a file attached to an email.
type Attachment struct {
	Filename    string
	MimeType    string
	Size        int64
	Data        []byte
	AttachmentID string
}

// GmailMessageURL returns the direct URL to view this message in Gmail.
func (e *ParsedEmail) GmailMessageURL() string {
	return fmt.Sprintf("https://mail.google.com/mail/u/0/#inbox/%s", e.MessageID)
}

// ParseMessage extracts structured data from a Gmail API message.
func ParseMessage(ctx context.Context, client *Client, msg *gm.Message) (*ParsedEmail, error) {
	email := &ParsedEmail{
		MessageID: msg.Id,
	}

	// Extract headers
	for _, header := range msg.Payload.Headers {
		switch strings.ToLower(header.Name) {
		case "subject":
			email.Subject = header.Value
		case "from":
			email.From = header.Value
		case "to":
			email.To = header.Value
		case "date":
			email.Date = header.Value
		}
	}

	// Extract body and attachments from payload
	extractParts(ctx, client, msg.Id, msg.Payload, email)

	return email, nil
}

func extractParts(ctx context.Context, client *Client, msgID string, part *gm.MessagePart, email *ParsedEmail) {
	if part == nil {
		return
	}

	mimeType := strings.ToLower(part.MimeType)

	// Handle leaf parts (no sub-parts)
	if len(part.Parts) == 0 {
		if part.Body != nil && part.Body.AttachmentId != "" {
			// This is an attachment
			att := Attachment{
				Filename:     part.Filename,
				MimeType:     mimeType,
				Size:         part.Body.Size,
				AttachmentID: part.Body.AttachmentId,
			}

			// Fetch attachment data for supported types
			if isResumeAttachment(part.Filename, mimeType) {
				data, err := client.GetAttachment(ctx, msgID, part.Body.AttachmentId)
				if err != nil {
					log.Printf("WARN: failed to fetch attachment %s: %v", part.Filename, err)
				} else {
					att.Data = data
				}
			}
			email.Attachments = append(email.Attachments, att)
		} else if part.Body != nil && part.Body.Data != "" {
			// This is inline content
			decoded, err := decodeBase64URL(part.Body.Data)
			if err != nil {
				log.Printf("WARN: failed to decode body part: %v", err)
				return
			}
			switch {
			case strings.HasPrefix(mimeType, "text/plain"):
				email.Body = string(decoded)
			case strings.HasPrefix(mimeType, "text/html"):
				email.HTMLBody = string(decoded)
			}
		}
		return
	}

	// Recurse into sub-parts
	for _, subPart := range part.Parts {
		extractParts(ctx, client, msgID, subPart, email)
	}
}

// isResumeAttachment checks if the file looks like a resume attachment.
func isResumeAttachment(filename, mimeType string) bool {
	lower := strings.ToLower(filename)
	resumeTypes := []string{
		"application/pdf",
		"application/msword",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	}
	for _, rt := range resumeTypes {
		if mimeType == rt {
			return true
		}
	}
	// Also check by extension
	for _, ext := range []string{".pdf", ".doc", ".docx"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}
