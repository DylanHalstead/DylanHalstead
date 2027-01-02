package activity

import (
	"fmt"
	"time"
)

// Window identifies a rolling set of local calendar days including today.
// The zero value disables a section.
type Window string

const (
	Year    Window = "12mo"
	Quarter Window = "90d"
)

func (w Window) Label() string {
	switch w {
	case Year:
		return "Last 12 months"
	case Quarter:
		return "Last 90 days"
	default:
		return ""
	}
}

func (w Window) start(today time.Time) (time.Time, error) {
	switch w {
	case "":
		return time.Time{}, nil
	case Quarter:
		return today.AddDate(0, 0, -89), nil
	case Year:
		return today.AddDate(0, 0, 1).AddDate(-1, 0, 0), nil
	default:
		return time.Time{}, fmt.Errorf("unsupported window %q (use %s or %s)", w, Year, Quarter)
	}
}

// dateKey uses UTC midnight for date arithmetic because local midnight can be skipped or repeated.
func dateKey(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// start is a date key; end is the exact observation instant in the report zone.
func inWindow(t, start, end time.Time) bool {
	return !start.IsZero() && !t.After(end) && !dateKey(t.In(end.Location())).Before(start)
}

func dayIndex(t, start time.Time) int {
	return int(dateKey(t).Sub(start) / (24 * time.Hour))
}
