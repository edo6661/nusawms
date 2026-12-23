package domain

import (
	"math"
	"sync"
	"time"
)

var (
	wibOnce sync.Once
	wibLoc  *time.Location
)

// WIBLocation returns Asia/Jakarta with a fixed UTC+7 fallback for minimal Windows/container environments.
func WIBLocation() *time.Location {
	wibOnce.Do(func() {
		loc, err := time.LoadLocation("Asia/Jakarta")
		if err != nil {
			loc = time.FixedZone("WIB", 7*60*60)
		}
		wibLoc = loc
	})
	return wibLoc
}

func TodayWIB(now time.Time) time.Time {
	t := now.In(WIBLocation())
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, WIBLocation())
}

func ComputeCapacityAlert(occupancy, maxCapacity int) (float64, CapacityAlertLevel) {
	if maxCapacity <= 0 {
		return 0, CapacityAlertNormal
	}
	pct := math.Round((float64(occupancy)/float64(maxCapacity))*10000) / 100
	switch {
	case pct >= 90:
		return pct, CapacityAlertCritical
	case pct >= 70:
		return pct, CapacityAlertWarning
	default:
		return pct, CapacityAlertNormal
	}
}

func ComputeExpiryAlert(expiry *time.Time, todayWIB time.Time) ExpiryAlertLevel {
	if expiry == nil {
		return ExpiryAlertNonPerishable
	}
	expDate := time.Date(expiry.Year(), expiry.Month(), expiry.Day(), 0, 0, 0, 0, WIBLocation())
	days := int(expDate.Sub(todayWIB).Hours() / 24)
	switch {
	case days < 0:
		return ExpiryAlertExpired
	case days <= 7:
		return ExpiryAlertCritical
	case days <= 30:
		return ExpiryAlertWarning
	default:
		return ExpiryAlertOK
	}
}
