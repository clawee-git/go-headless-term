package headlessterm

func (t *Terminal) lowestRowBelowCursor() int {
	if t.cursor.Row < t.scrollBottom {
		return t.scrollBottom - 1
	}
	return t.rows - 1
}

func (t *Terminal) highestRowAboveCursor() int {
	if t.cursor.Row >= t.scrollTop {
		return t.scrollTop
	}
	return 0
}

func (t *Terminal) cursorDownOrScroll() {
	regionReachesLastRow := t.scrollBottom == t.rows
	if t.cursor.Row == t.scrollBottom-1 && !(t.autoResize && regionReachesLastRow) {
		t.scrollActiveRegionUp(1)
		return
	}
	if t.cursor.Row >= t.rows-1 && !t.autoResize {
		return
	}

	t.cursor.Row++
	if t.cursor.Row >= t.rows {
		t.activeBuffer.GrowRows(t.cursor.Row - t.rows + 1)
		t.rows = t.activeBuffer.Rows()
		if regionReachesLastRow {
			t.scrollBottom = t.rows
		}
	}
}

func (t *Terminal) cursorStuckBelowRegion() bool {
	return t.cursor.Row >= t.rows-1 && t.cursor.Row >= t.scrollBottom
}
