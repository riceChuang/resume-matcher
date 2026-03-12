package filter

import (
	"strings"

	"github.com/riceChuang/resume-matcher/internal/gmail"
)

// Result holds the outcome of the filter check.
type Result struct {
	Passed       bool
	Reasons      []string
	MatchedJobID string // Job ID parsed from subject, if any
	HasResume    bool   // Whether a resume attachment was found
}

// JobEntry holds a job's ID and title for subject matching.
type JobEntry struct {
	ID    string
	Title string
}

// Filter applies rule-based checks to determine if an email is likely a resume.
type Filter struct {
	keywords []string
	senders  []string
	jobs     []JobEntry
}

// New creates a Filter with the given configuration.
func New(keywords, senders []string, jobs []JobEntry) *Filter {
	return &Filter{
		keywords: keywords,
		senders:  senders,
		jobs:     jobs,
	}
}

// Check applies all filter rules to the parsed email and returns a result.
func (f *Filter) Check(email *gmail.ParsedEmail) *Result {
	result := &Result{}

	// Check subject keywords
	subjectLower := strings.ToLower(email.Subject)
	for _, kw := range f.keywords {
		if strings.Contains(subjectLower, strings.ToLower(kw)) {
			result.Passed = true
			result.Reasons = append(result.Reasons, "subject contains keyword: "+kw)
			break
		}
	}

	// Check sender whitelist (if configured, this is an additional pass condition)
	if len(f.senders) > 0 {
		fromLower := strings.ToLower(email.From)
		for _, sender := range f.senders {
			if strings.Contains(fromLower, strings.ToLower(sender)) {
				result.Passed = true
				result.Reasons = append(result.Reasons, "sender matches whitelist: "+sender)
				break
			}
		}
	}

	// Check for resume attachments
	for _, att := range email.Attachments {
		if isResumeFile(att.Filename, att.MimeType) {
			result.HasResume = true
			result.Passed = true
			result.Reasons = append(result.Reasons, "has resume attachment: "+att.Filename)
			break
		}
	}

	// Try to match job ID from subject
	result.MatchedJobID = f.extractJobID(email.Subject)

	return result
}

// extractJobID tries to find a job ID or title reference in the subject line.
func (f *Filter) extractJobID(subject string) string {
	subjectLower := strings.ToLower(subject)
	for _, job := range f.jobs {
		// Match by job ID
		if strings.Contains(subjectLower, strings.ToLower(job.ID)) {
			return job.ID
		}
		// Match by job title
		if job.Title != "" && strings.Contains(subjectLower, strings.ToLower(job.Title)) {
			return job.ID
		}
	}
	return ""
}

func isResumeFile(filename, mimeType string) bool {
	lower := strings.ToLower(filename)
	resumeMimeTypes := map[string]bool{
		"application/pdf": true,
		"application/msword": true,
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
	}
	if resumeMimeTypes[strings.ToLower(mimeType)] {
		return true
	}
	for _, ext := range []string{".pdf", ".doc", ".docx"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}
