package activity

import (
	"testing"
	"time"
)

func TestWindows(t *testing.T) {
	today := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		window       Window
		start, label string
	}{{Year, "2023-03-02", "Last 12 months"}, {Quarter, "2023-12-03", "Last 90 days"}} {
		t.Run(string(tc.window), func(t *testing.T) {
			start, err := tc.window.start(today)
			if err != nil {
				t.Fatal(err)
			}
			if start.Format(time.DateOnly) != tc.start || tc.window.Label() != tc.label {
				t.Fatalf("got %s: %s", tc.window.Label(), start)
			}
		})
	}
}
