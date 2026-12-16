package httpapi

import "testing"

func TestLabOrderStatusTransitions(t *testing.T) {
	allowed := [][2]string{
		{"ordered", "sample_collected"},
		{"ordered", "cancelled"},
		{"sample_collected", "in_progress"},
		{"sample_collected", "cancelled"},
		{"in_progress", "completed"},
	}
	for _, pair := range allowed {
		if !canTransitionLabStatus(pair[0], pair[1]) {
			t.Errorf("expected lab transition %s -> %s to be allowed", pair[0], pair[1])
		}
	}

	blocked := [][2]string{
		{"ordered", "completed"},
		{"ordered", "in_progress"},
		{"in_progress", "cancelled"},
		{"completed", "in_progress"},
		{"completed", "cancelled"},
		{"cancelled", "ordered"},
		{"cancelled", "sample_collected"},
	}
	for _, pair := range blocked {
		if canTransitionLabStatus(pair[0], pair[1]) {
			t.Errorf("expected lab transition %s -> %s to be blocked", pair[0], pair[1])
		}
	}
}

func TestPharmacyOrderStatusTransitions(t *testing.T) {
	allowed := [][2]string{
		{"ordered", "preparing"},
		{"ordered", "cancelled"},
		{"preparing", "ready"},
		{"preparing", "cancelled"},
		{"ready", "dispensed"},
	}
	for _, pair := range allowed {
		if !canTransitionPharmacyStatus(pair[0], pair[1]) {
			t.Errorf("expected pharmacy transition %s -> %s to be allowed", pair[0], pair[1])
		}
	}

	blocked := [][2]string{
		{"ordered", "ready"},
		{"ordered", "dispensed"},
		{"preparing", "dispensed"},
		{"ready", "cancelled"},
		{"dispensed", "ready"},
		{"dispensed", "cancelled"},
		{"cancelled", "preparing"},
	}
	for _, pair := range blocked {
		if canTransitionPharmacyStatus(pair[0], pair[1]) {
			t.Errorf("expected pharmacy transition %s -> %s to be blocked", pair[0], pair[1])
		}
	}
}
