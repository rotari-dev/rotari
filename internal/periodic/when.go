package periodic

import (
	"fmt"
	"time"
)

// When is how often a task has a round: every Every, or, when At is set, each
// day at that time of this host, "HH:MM".
type When struct {
	Every time.Duration
	At    string
}

// atLayout is the form of a time of day.
const atLayout = "15:04"

// ParseAt checks a time of day, which must be written with two digits each.
func ParseAt(text string) error {
	if parsed, err := time.Parse(atLayout, text); err != nil || parsed.Format(atLayout) != text {
		return fmt.Errorf("invalid time of day %q: want HH:MM, such as 02:00", text)
	}
	return nil
}

// after is the first round after last, in now's time zone. A time of day that
// a clock change leaves out comes as much later as the clock jumps.
func (when When) after(last, now time.Time) time.Time {
	if when.At == "" {
		return last.Add(when.Every)
	}
	at, err := time.Parse(atLayout, when.At)
	if err != nil {
		// What is kept in a file was checked by ParseAt.
		return now.Add(24 * time.Hour)
	}
	last = last.In(now.Location())
	for day := 0; ; day++ {
		next := time.Date(last.Year(), last.Month(), last.Day()+day, at.Hour(), at.Minute(), 0, 0, now.Location())
		if next.After(last) {
			return next
		}
	}
}
