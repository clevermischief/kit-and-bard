package zone

// QuietHour reports whether hour falls in the local half-open window. Equal bounds disable it.
func QuietHour(hour, start, end int) bool {
	if start == end {
		return false
	}
	if start < end {
		return hour >= start && hour < end
	}
	return hour >= start || hour < end
}
