package models

// handleScrollKey applies shared scroll-key navigation to offset.
// It reports whether key was a scroll key.
func handleScrollKey(key string, offset *int, pageHeight int) bool {
	switch key {
	case "up", "k":
		*offset -= 3
		if *offset < 0 {
			*offset = 0
		}
		return true
	case "down", "j":
		*offset += 3
		return true
	case "pgup":
		*offset -= pageHeight / 2
		if *offset < 0 {
			*offset = 0
		}
		return true
	case "pgdown":
		*offset += pageHeight / 2
		return true
	}
	return false
}

// moveCursor moves cursor by delta within [0, count-1], preserving the
// existing cursor when movement would leave the list.
func moveCursor(cursor, delta, count int) int {
	if delta < 0 {
		if cursor <= 0 {
			return cursor
		}
		next := cursor + delta
		if next < 0 {
			return 0
		}
		return next
	}
	if delta > 0 {
		if cursor >= count-1 {
			return cursor
		}
		next := cursor + delta
		if next >= count {
			return count - 1
		}
		return next
	}
	return cursor
}
