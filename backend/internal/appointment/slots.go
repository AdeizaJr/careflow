package appointment

import (
	"fmt"
	"sort"
	"time"
)

const (
	StatusScheduled  = "scheduled"
	StatusCheckedIn  = "checked_in"
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
	StatusCancelled  = "cancelled"
	StatusNoShow     = "no_show"
)

// ScheduleBlock represents a doctor's availability window on a given day.
type ScheduleBlock struct {
	StartHour       int
	StartMin        int
	EndHour         int
	EndMin          int
	SlotDurationMin int
}

// TimeRange represents an occupied or blocked interval in UTC.
type TimeRange struct {
	Start time.Time
	End   time.Time
}

// Slot is a single bookable time slot returned to the client.
type Slot struct {
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	Label     string    `json:"label"`
	Available bool      `json:"available"`
}

// CanTransition validates legal appointment status transitions per docs/workflows.md.
func CanTransition(from, to string) bool {
	switch from {
	case StatusScheduled:
		return to == StatusCheckedIn || to == StatusCancelled || to == StatusNoShow
	case StatusCheckedIn:
		return to == StatusInProgress || to == StatusCancelled
	case StatusInProgress:
		return to == StatusCompleted
	default:
		return false
	}
}

// GenerateSlots builds sorted time slots for a target calendar date in the hospital's timezone,
// marking any slot overlapping booked ranges, time-off ranges, or already in the past as unavailable.
func GenerateSlots(
	year int,
	month time.Month,
	day int,
	loc *time.Location,
	blocks []ScheduleBlock,
	busy []TimeRange,
	now time.Time,
) []Slot {
	if loc == nil {
		loc = time.UTC
	}

	seen := make(map[int64]bool)
	var slots []Slot

	for _, b := range blocks {
		if b.SlotDurationMin < 10 {
			continue
		}
		dur := time.Duration(b.SlotDurationMin) * time.Minute
		cursor := time.Date(year, month, day, b.StartHour, b.StartMin, 0, 0, loc)
		blockEnd := time.Date(year, month, day, b.EndHour, b.EndMin, 0, 0, loc)

		for !cursor.Add(dur).After(blockEnd) {
			slotStart := cursor.UTC()
			slotEnd := cursor.Add(dur).UTC()
			key := slotStart.Unix()
			if !seen[key] {
				seen[key] = true
				avail := !slotStart.Before(now.UTC()) && !overlapsAny(slotStart, slotEnd, busy)
				slots = append(slots, Slot{
					Start:     slotStart,
					End:       slotEnd,
					Label:     cursor.Format("15:04"),
					Available: avail,
				})
			}
			cursor = cursor.Add(dur)
		}
	}

	sort.Slice(slots, func(i, j int) bool {
		return slots[i].Start.Before(slots[j].Start)
	})
	return slots
}

func overlapsAny(start, end time.Time, busy []TimeRange) bool {
	for _, r := range busy {
		if start.Before(r.End) && end.After(r.Start) {
			return true
		}
	}
	return false
}

// ParseClockHHMM parses "HH:MM" or "HH:MM:SS" into hour and minute.
func ParseClockHHMM(s string) (int, int, error) {
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil {
		return 0, 0, fmt.Errorf("invalid time format %q", s)
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, fmt.Errorf("time out of range %q", s)
	}
	return h, m, nil
}
