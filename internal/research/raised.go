package research

import (
	"regexp"
	"strings"
)

// planNumber is the number a question of the plan was given, as the list it
// read numbers those before it, R2. or 3., ofFact its words for the facts it
// grew from, and aFact any other mention of one: none means a thing to
// anybody who does not have the file.
var (
	planNumber = regexp.MustCompile(`^(?:[RQ]?\d+[.):]\s+)+`)
	ofFact     = regexp.MustCompile(`(?i),?\s+\(?(?:as )?(?:mentioned|stated|named|described|given|cited|noted) (?:in|by) facts? \d+(?:(?:, | and |, and | or )(?:facts? )?\d+)*\)?`)
	aFact      = regexp.MustCompile(`(?i)\bfacts? \d+`)
)

// raised is a question of the plan as it stands alone, empty for what asks
// nothing. Of the 22 that eight stories of 26 December 2026 raised, five began
// with a number of the plan, two of which went to the web like that, and one
// was no question: "The vulnerability involves a single transaction
// authorization through an internal AI application."
func raised(text string) string {
	text = strings.TrimSpace(ofFact.ReplaceAllString(planNumber.ReplaceAllString(text, ""), ""))
	if !strings.HasSuffix(text, "?") || aFact.MatchString(text) {
		return ""
	}
	return text
}
