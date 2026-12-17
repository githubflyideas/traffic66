package notify

import "time"

// LastPeriod is the latest whole period of the kind (see Periods) whose
// report is due at now: it ended at a midnight on now's clock, and the
// hour it is sent at has come. Days run from midnight, weeks from Monday,
// months from the first.
func LastPeriod(kind string, hour int, now time.Time) (from, to time.Time) {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	back := func(t time.Time) time.Time {
		switch kind {
		case "week":
			return t.AddDate(0, 0, -7)
		case "month":
			return t.AddDate(0, -1, 0)
		}
		return t.AddDate(0, 0, -1)
	}
	switch kind {
	case "week":
		to = day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	case "month":
		to = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	default:
		to = day
	}
	if now.Before(time.Date(to.Year(), to.Month(), to.Day(), hour, 0, 0, 0, to.Location())) {
		to = back(to)
	}
	return back(to), to
}

// PeriodName names a period in a subject line and a file name: the day,
// the Monday the week starts on, or the month.
func PeriodName(kind string, from time.Time) string {
	switch kind {
	case "week":
		return "week of " + from.Format("2006-01-02")
	case "month":
		return from.Format("2006-01")
	}
	return from.Format("2006-01-02")
}
