package policy

import "time"

// BusinessTimeZone identifies the calendar used for attendance dates and periods.
const BusinessTimeZone = "Asia/Taipei"

// FixedBusinessLocation preserves the UTC+8 default for adapters without a configured location.
func FixedBusinessLocation() *time.Location {
	return time.FixedZone(BusinessTimeZone, 8*60*60)
}
