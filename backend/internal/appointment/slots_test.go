package appointment

import (
	"testing"
	"time"
)

func TestCanTransition(t *testing.T) {
	cases := []struct {
		from, to string
		want     bool
	}{
		{StatusScheduled, StatusCheckedIn, true},
		{StatusScheduled, StatusCancelled, true},
		{StatusScheduled, StatusNoShow, true},
		{StatusScheduled, StatusCompleted, false},
		{StatusCheckedIn, StatusInProgress, true},
		{StatusCheckedIn, StatusCancelled, true},
		{StatusCheckedIn, StatusCompleted, false},
		{StatusInProgress, StatusCompleted, true},
		{StatusInProgress, StatusCancelled, false},
		{StatusCompleted, StatusCancelled, false},
		{StatusCancelled, StatusScheduled, false},
	}

	for _, tc := range cases {
		if got := CanTransition(tc.from, tc.to); got != tc.want {
			t.Errorf("CanTransition(%s -> %s) = %v, want %v", tc.from, tc.to, got, tc.want)
		}
	}
}

func TestGenerateSlots(t *testing.T) {
	loc, err := time.LoadLocation("Africa/Lagos")
	if err != nil {
		loc = time.FixedZone("WAT", 3600)
	}

	blocks := []ScheduleBlock{
		{StartHour: 9, StartMin: 0, EndHour: 11, EndMin: 0, SlotDurationMin: 30},
	}

	// 09:30 - 10:00 WAT is already booked
	bookedStart := time.Date(2026, 12, 20, 9, 30, 0, 0, loc).UTC()
	bookedEnd := time.Date(2026, 12, 20, 10, 0, 0, 0, loc).UTC()
	now := time.Date(2026, 12, 20, 9, 15, 0, 0, loc).UTC() // 09:00 is in the past

	slots := GenerateSlots(2026, 12, 20, loc, blocks, []TimeRange{{Start: bookedStart, End: bookedEnd}}, now)
	if len(slots) != 4 {
		t.Fatalf("expected 4 slots, got %d", len(slots))
	}

	expected := []struct {
		label string
		avail bool
	}{
		{"09:00", false}, // past
		{"09:30", false}, // booked
		{"10:00", true},
		{"10:30", true},
	}

	for i, exp := range expected {
		if slots[i].Label != exp.label || slots[i].Available != exp.avail {
			t.Errorf("slot %d = (%s, avail=%v), want (%s, avail=%v)",
				i, slots[i].Label, slots[i].Available, exp.label, exp.avail)
		}
	}
}
