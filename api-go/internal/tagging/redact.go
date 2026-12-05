package tagging

import "regexp"

const redactedAddress = "[address]"

var addressPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b[A-Z]{1,2}[0-9][A-Z0-9]?\s*[0-9][A-Z]{2}\b`),
	regexp.MustCompile(`(?i)\b\d+[A-Z]?(?:\s*-\s*\d+[A-Z]?)?,?\s+(?:(?:St\.|[A-Z][a-z']+)\s+){1,3}(?:Road|Rd|Street|St|Lane|Ln|Avenue|Ave|Close|Drive|Dr|Way|Gardens|Gdns|Crescent|Place|Court|Terrace|Grove|Hill|Park|Rise|Row|Walk|Square|Mews|View|Green|Parade)\b`),
}

// Redact replaces UK postcodes and numbered street addresses in a description
// with "[address]". It is idempotent.
func Redact(description string) string {
	for _, pattern := range addressPatterns {
		description = pattern.ReplaceAllString(description, redactedAddress)
	}
	return description
}
