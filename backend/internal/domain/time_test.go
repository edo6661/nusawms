package domain

import (
	"testing"
	"time"
)

func TestComputeCapacityAlert(t *testing.T) {
	cases := []struct {
		name        string
		occupancy   int
		maxCapacity int
		wantAlert   CapacityAlertLevel
	}{
		{"empty", 0, 100, CapacityAlertNormal},
		{"normal_upper", 69, 100, CapacityAlertNormal},
		{"warning_lower", 70, 100, CapacityAlertWarning},
		{"warning_upper", 89, 100, CapacityAlertWarning},
		{"critical_lower", 90, 100, CapacityAlertCritical},
		{"full", 100, 100, CapacityAlertCritical},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, got := ComputeCapacityAlert(tc.occupancy, tc.maxCapacity)
			if got != tc.wantAlert {
				t.Fatalf("got %s, want %s", got, tc.wantAlert)
			}
		})
	}
}

func TestComputeExpiryAlert(t *testing.T) {
	today := time.Date(2026, 12, 24, 0, 0, 0, 0, WIBLocation())
	day := func(offset int) *time.Time {
		d := today.AddDate(0, 0, offset)
		return &d
	}

	cases := []struct {
		name string
		exp  *time.Time
		want ExpiryAlertLevel
	}{
		{"non_perishable", nil, ExpiryAlertNonPerishable},
		{"expired", day(-1), ExpiryAlertExpired},
		{"critical_today", day(0), ExpiryAlertCritical},
		{"critical_7d", day(7), ExpiryAlertCritical},
		{"warning_8d", day(8), ExpiryAlertWarning},
		{"warning_30d", day(30), ExpiryAlertWarning},
		{"ok_31d", day(31), ExpiryAlertOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeExpiryAlert(tc.exp, today)
			if got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}
