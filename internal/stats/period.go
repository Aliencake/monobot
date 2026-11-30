package stats

import (
	"fmt"
	"time"

	"monobot/internal/config"
)

// DateLayout is the calendar-date syntax accepted by ParsePeriod.
const DateLayout = "2006-01-02"

// Period is a half-open Unix-second interval [FromUnix, ToUnix).
type Period struct {
	FromUnix int64
	ToUnix   int64
}

// ParsePeriod converts inclusive Kyiv calendar dates into a half-open period.
// AddDate advances the calendar day correctly across 23- and 25-hour DST days.
func ParsePeriod(firstDate, lastDate string) (Period, error) {
	location, err := time.LoadLocation(config.KyivLocationName)
	if err != nil {
		return Period{}, fmt.Errorf("load report timezone: %w", err)
	}

	firstDay, err := time.ParseInLocation(DateLayout, firstDate, location)
	if err != nil {
		return Period{}, fmt.Errorf("first report date must be a valid YYYY-MM-DD date")
	}
	lastDay, err := time.ParseInLocation(DateLayout, lastDate, location)
	if err != nil {
		return Period{}, fmt.Errorf("last report date must be a valid YYYY-MM-DD date")
	}
	if lastDay.Before(firstDay) {
		return Period{}, fmt.Errorf("last report date must not precede the first date")
	}

	dayAfterLast := lastDay.AddDate(0, 0, 1)
	return Period{FromUnix: firstDay.Unix(), ToUnix: dayAfterLast.Unix()}, nil
}
