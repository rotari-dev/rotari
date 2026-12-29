package periodic

import (
	"testing"
	"time"
)

// A task with a time of day has its first round at the next such time after
// it was first seen on, one round for every time missed, and none for a time
// that passed while it was off or had another time.
func TestTimeOfDayFallsDue(t *testing.T) {
	day := func(date, hour, minute int) time.Time { return time.Date(2026, 12, date, hour, minute, 0, 0, time.UTC) }
	when := When{At: "02:00"}
	since := Record{DailyAt: "02:00", DailySince: day(20, 9, 0)}
	ran := since
	ran.LastRoundAt = day(24, 2, 0).Add(20 * time.Second)
	failed := ran
	failed.LastTriedAt, failed.Error = day(25, 2, 1), "x"
	skipped := ran
	skipped.SkippedAt, skipped.Skipped = day(25, 2, 1), "x"
	for _, test := range []struct {
		name   string
		record Record
		now    time.Time
		due    bool
		next   time.Time
	}{
		{"never seen", Record{}, day(24, 9, 0), false, day(25, 2, 0)},
		{"first round missed", since, day(24, 9, 0), true, day(24, 9, 0)},
		{"ran today", ran, day(24, 9, 0), false, day(25, 2, 0)},
		{"a minute early", ran, day(25, 1, 59), false, day(25, 2, 0)},
		{"on time", ran, day(25, 2, 0), true, day(25, 2, 0)},
		{"missed three", ran, day(27, 12, 0), true, day(27, 12, 0)},
		{"failed", failed, day(25, 2, 5), false, day(25, 2, 11)},
		{"failed 10m ago", failed, day(25, 2, 11), true, day(25, 2, 11)},
		{"skipped", skipped, day(25, 9, 0), false, day(26, 2, 0)},
		{"another time since", Record{LastRoundAt: day(24, 2, 0), DailyAt: "09:00", DailySince: day(20, 0, 0)}, day(24, 10, 0), false, day(25, 2, 0)},
	} {
		if got := test.record.Due(when, test.now); got != test.due {
			t.Errorf("%s: due = %v, want %v", test.name, got, test.due)
		}
		if got := test.record.Next(when, test.now); !got.Equal(test.next) {
			t.Errorf("%s: next = %v, want %v", test.name, got, test.next)
		}
	}
	off, changed := ran.Settle(when, false, day(24, 9, 0))
	if !changed || off.DailyAt != "" || !off.DailySince.IsZero() || off.LastRoundAt != ran.LastRoundAt {
		t.Errorf("turned off = %+v, %v", off, changed)
	}
	on, changed := off.Settle(when, true, day(28, 9, 0))
	if !changed || on.Due(when, day(28, 9, 1)) {
		t.Errorf("turned on again = %+v, %v; want no round before the next time", on, changed)
	}
	if _, changed := on.Settle(when, true, day(29, 9, 0)); changed {
		t.Error("a settled record changed")
	}
}

// A day has one round on both days a clock changes.
func TestTimeOfDayAcrossClockChanges(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	for _, test := range []struct {
		name       string
		start, end time.Time
	}{
		{"spring", time.Date(2026, 3, 6, 12, 0, 0, 0, zone), time.Date(2026, 3, 10, 12, 0, 0, 0, zone)},
		{"autumn", time.Date(2026, 10, 30, 12, 0, 0, 0, zone), time.Date(2026, 11, 3, 12, 0, 0, 0, zone)},
	} {
		for _, at := range []string{"01:30", "02:30"} {
			when := When{At: at}
			record, _ := Record{}.Settle(when, true, test.start)
			days := map[int]int{}
			for now := test.start; now.Before(test.end); now = now.Add(time.Minute) {
				if record.Due(when, now) {
					record.LastRoundAt = now
					days[now.Day()]++
				}
			}
			if len(days) != 4 {
				t.Errorf("%s at %s: rounds by day = %v, want 4 days", test.name, at, days)
			}
			for day, rounds := range days {
				if rounds != 1 {
					t.Errorf("%s at %s: %d rounds on day %d", test.name, at, rounds, day)
				}
			}
		}
	}
}

func TestParseAt(t *testing.T) {
	for text, ok := range map[string]bool{"02:00": true, "23:59": true, "2:00": false, "24:00": false, "02:00:00": false, "": false} {
		if err := ParseAt(text); (err == nil) != ok {
			t.Errorf("ParseAt(%q) = %v", text, err)
		}
	}
}
