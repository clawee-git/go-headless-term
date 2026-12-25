package headlessterm

import (
	"slices"
	"testing"
)

const filledFiveRows = "a\r\nb\r\nc\r\nd\r\ne"

type scrollRegionCase struct {
	name   string
	input  string
	want   []string
	cursor [2]int
}

func runScrollRegionCases(t *testing.T, setup string, cases []scrollRegionCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			term := New(WithSize(5, 5))
			term.WriteString(setup + c.input)
			if got := screenText(term); !slices.Equal(got, c.want) {
				t.Errorf("screen = %q, want %q", got, c.want)
			}
			if row, col := term.CursorPos(); row != c.cursor[0] || col != c.cursor[1] {
				t.Errorf("cursor = (%d, %d), want (%d, %d)", row, col, c.cursor[0], c.cursor[1])
			}
		})
	}
}

func TestScrollRegionSixLines(t *testing.T) {
	const six = "1\r\n2\r\n3\r\n4\r\n5\r\n6"
	runScrollRegionCases(t, "", []scrollRegionCase{
		{"limited region keeps its full height", "\x1b[1;4r" + six, []string{"3", "4", "5", "6", ""}, [2]int{3, 1}},
		{"explicit full height", "\x1b[1;5r" + six, []string{"2", "3", "4", "5", "6"}, [2]int{4, 1}},
		{"no parameters", "\x1b[r" + six, []string{"2", "3", "4", "5", "6"}, [2]int{4, 1}},
		{"no parameters after a limited region", "\x1b[2;3r\x1b[r" + six, []string{"2", "3", "4", "5", "6"}, [2]int{4, 1}},
	})
}

func TestScrollRegionLineFeed(t *testing.T) {
	runScrollRegionCases(t, filledFiveRows, []scrollRegionCase{
		{"at the region's last row", "\x1b[2;4r\x1b[4;1H\n", []string{"a", "c", "d", "", "e"}, [2]int{3, 0}},
		{"one above the region's last row", "\x1b[2;4r\x1b[3;1H\n", []string{"a", "b", "c", "d", "e"}, [2]int{3, 0}},
		{"region reaching the last row", "\x1b[3r\x1b[5;1H\n", []string{"a", "b", "d", "e", ""}, [2]int{4, 0}},
		{"just below the region", "\x1b[1;3r\x1b[4;1H\n", []string{"a", "b", "c", "d", "e"}, [2]int{4, 0}},
		{"last row below the region", "\x1b[1;3r\x1b[5;1H\n\n", []string{"a", "b", "c", "d", "e"}, [2]int{4, 0}},
		{"last row just below the region", "\x1b[1;4r\x1b[5;1H\n", []string{"a", "b", "c", "d", "e"}, [2]int{4, 0}},
		{"above the region", "\x1b[3;5r\x1b[1;1H\n", []string{"a", "b", "c", "d", "e"}, [2]int{1, 0}},
		{"from above into the region", "\x1b[3;5r\x1b[2;1H\n", []string{"a", "b", "c", "d", "e"}, [2]int{2, 0}},
		{"origin mode at the region's last row", "\x1b[2;4r\x1b[?6h\x1b[3;1H\n", []string{"a", "c", "d", "", "e"}, [2]int{3, 0}},
	})
}

func TestScrollRegionWrap(t *testing.T) {
	runScrollRegionCases(t, filledFiveRows, []scrollRegionCase{
		{"at the region's last row", "\x1b[2;4r\x1b[4;1H123456", []string{"a", "c", "12345", "6", "e"}, [2]int{3, 1}},
		{"wide character at the region's last row", "\x1b[2;4r\x1b[4;5H界", []string{"a", "c", "d", "界", "e"}, [2]int{3, 2}},
		{"region reaching the last row", "\x1b[3;5r\x1b[5;1H123456", []string{"a", "b", "d", "12345", "6"}, [2]int{4, 1}},
		{"just below the region", "\x1b[1;3r\x1b[4;1H123456", []string{"a", "b", "c", "12345", "6"}, [2]int{4, 1}},
		{"last row below the region", "\x1b[1;3r\x1b[5;1H123456", []string{"a", "b", "c", "d", "62345"}, [2]int{4, 1}},
		{"above the region", "\x1b[4;5r\x1b[1;1H123456", []string{"12345", "6", "c", "d", "e"}, [2]int{1, 1}},
		{"from above into the region", "\x1b[3;5r\x1b[2;1H123456", []string{"a", "12345", "6", "d", "e"}, [2]int{2, 1}},
	})
}

func TestScrollRegionLineEdits(t *testing.T) {
	runScrollRegionCases(t, filledFiveRows+"\x1b[2;4r", []scrollRegionCase{
		{"insert line at the region's last row", "\x1b[4;1H\x1b[L", []string{"a", "b", "c", "", "e"}, [2]int{3, 0}},
		{"delete line at the region's last row", "\x1b[4;1H\x1b[M", []string{"a", "b", "c", "", "e"}, [2]int{3, 0}},
		{"insert line at the region's first row", "\x1b[2;1H\x1b[L", []string{"a", "", "b", "c", "e"}, [2]int{1, 0}},
		{"delete line at the region's first row", "\x1b[2;1H\x1b[M", []string{"a", "c", "d", "", "e"}, [2]int{1, 0}},
		{"insert line below the region", "\x1b[5;1H\x1b[L", []string{"a", "b", "c", "d", "e"}, [2]int{4, 0}},
		{"delete line below the region", "\x1b[5;1H\x1b[M", []string{"a", "b", "c", "d", "e"}, [2]int{4, 0}},
		{"reverse index at the region's first row", "\x1b[2;1H\x1bM", []string{"a", "", "b", "c", "e"}, [2]int{1, 0}},
		{"scroll up", "\x1b[S", []string{"a", "c", "d", "", "e"}, [2]int{0, 0}},
		{"scroll down", "\x1b[T", []string{"a", "", "b", "c", "e"}, [2]int{0, 0}},
	})
}

func TestScrollRegionBounds(t *testing.T) {
	cases := []struct {
		name        string
		rows        int
		input       string
		top, bottom int
	}{
		{"limited", 5, "\x1b[2;4r", 1, 4},
		{"explicit full height", 5, "\x1b[1;5r", 0, 5},
		{"no parameters", 5, "\x1b[2;4r\x1b[r", 0, 5},
		{"top only", 5, "\x1b[3r", 2, 5},
		{"bottom only", 5, "\x1b[;3r", 0, 3},
		{"bottom past the last row", 5, "\x1b[2;9r", 1, 5},
		{"two rows", 5, "\x1b[2;3r", 1, 3},
		{"two rows on a two-row screen", 2, "\x1b[1;2r", 0, 2},
		{"one row on a two-row screen ignored", 2, "\x1b[2;2r", 0, 2},
		{"one-row screen", 1, "\x1b[1;1r", 0, 1},
		{"one-row screen, no parameters", 1, "\x1b[r", 0, 1},
		{"one-row screen, top past the last row", 1, "\x1b[2r", 0, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			term := New(WithSize(c.rows, 5))
			term.WriteString(c.input)
			if top, bottom := term.ScrollRegion(); top != c.top || bottom != c.bottom {
				t.Errorf("region = (%d, %d), want (%d, %d)", top, bottom, c.top, c.bottom)
			}
		})
	}
}

func TestScrollRegionTooShortIsIgnored(t *testing.T) {
	for _, short := range []string{"\x1b[3;3r", "\x1b[5;5r", "\x1b[5r", "\x1b[4;2r"} {
		t.Run(short[1:], func(t *testing.T) {
			term := New(WithSize(5, 5))
			term.WriteString("\x1b[2;4r\x1b[3;2H" + short)
			if top, bottom := term.ScrollRegion(); top != 1 || bottom != 4 {
				t.Errorf("region = (%d, %d), want (1, 4)", top, bottom)
			}
			if row, col := term.CursorPos(); row != 2 || col != 1 {
				t.Errorf("cursor = (%d, %d), want (2, 1)", row, col)
			}
		})
	}
}

func TestScrollRegionScrollback(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  int
	}{
		{"line feed at the region's last row", "\x1b[1;4r\x1b[4;1H\n", 1},
		{"line feed below the region", "\x1b[1;4r\x1b[5;1H\n", 0},
		{"line feed at the last row of a region below the top", "\x1b[2;4r\x1b[4;1H\n", 0},
		{"line feed in the explicit full height", "\x1b[1;5r\x1b[5;1H\n", 1},
		{"line feed above the region", "\x1b[3;5r\x1b[1;1H\n", 0},
		{"wrap at the region's last row", "\x1b[1;4r\x1b[4;80Hxy", 1},
		{"wrap below the region", "\x1b[1;4r\x1b[5;80Hxy", 0},
		{"alternate screen", "\x1b[?1049h\x1b[1;4r\x1b[4;1H\n", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			term, storage := newScrollbackTerm(5)
			term.WriteString(filledFiveRows + c.input)
			if storage.pushCount != c.want {
				t.Fatalf("scrollback pushes = %d, want %d", storage.pushCount, c.want)
			}
			if c.want == 1 && storage.Line(0)[0].Char != 'a' {
				t.Errorf("pushed line starts with %q, want 'a'", storage.Line(0)[0].Char)
			}
		})
	}
}

func TestScrollRegionAlternateScreen(t *testing.T) {
	const alternate = "\x1b[?1049h\x1b[H"
	runScrollRegionCases(t, alternate+filledFiveRows, []scrollRegionCase{
		{"line feed at the region's last row", "\x1b[1;4r\x1b[4;1H\n", []string{"b", "c", "d", "", "e"}, [2]int{3, 0}},
		{"line feed below the region", "\x1b[1;4r\x1b[5;1H\n", []string{"a", "b", "c", "d", "e"}, [2]int{4, 0}},
	})
}

func TestScrollRegionOneRowScreen(t *testing.T) {
	for _, region := range []string{"\x1b[r", "\x1b[1;1r"} {
		term := New(WithSize(1, 5))
		term.WriteString(region + "a\r\nb")
		if got := term.LineContent(0); got != "b" {
			t.Errorf("after %q and a line feed: %q, want \"b\"", region, got)
		}
		term.WriteString("\r123456")
		if got := term.LineContent(0); got != "6" {
			t.Errorf("after %q and a wrap: %q, want \"6\"", region, got)
		}
	}
}

func TestScrollRegionAutoResize(t *testing.T) {
	cases := []struct {
		name        string
		input       string
		want        []string
		top, bottom int
	}{
		{"line feed at a limited region's last row scrolls", "\x1b[1;4r\x1b[4;1H\n", []string{"b", "c", "d", "", "e"}, 0, 4},
		{"line feed below the region moves down", "\x1b[1;3r\x1b[4;1H\nx", []string{"a", "b", "c", "d", "x"}, 0, 3},
		{"line feed on the last row grows", "\x1b[1;3r\x1b[5;1H\nx", []string{"a", "b", "c", "d", "e", "x"}, 0, 3},
		{"full height grows with the buffer", "\x1b[1;5r\x1b[5;1H\nx\r\ny", []string{"a", "b", "c", "d", "e", "x", "y"}, 0, 7},
		{"region reaching the last row grows with the buffer", "\x1b[3r\x1b[5;1H\nx", []string{"a", "b", "c", "d", "e", "x"}, 2, 6},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			term := New(WithSize(5, 5), WithAutoResize())
			term.WriteString(filledFiveRows + c.input)
			if got := screenText(term); !slices.Equal(got, c.want) {
				t.Errorf("screen = %q, want %q", got, c.want)
			}
			if top, bottom := term.ScrollRegion(); top != c.top || bottom != c.bottom {
				t.Errorf("region = (%d, %d), want (%d, %d)", top, bottom, c.top, c.bottom)
			}
		})
	}
}

func TestScrollRegionWrappedFlag(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  []bool
	}{
		{"scrolled with the region", "\x1b[2;4r\x1b[4;1H123456", []bool{false, false, true, false, false}},
		{"moved down below the region", "\x1b[1;3r\x1b[4;1H123456", []bool{false, false, false, true, false}},
		{"overwritten in place on the last row", "\x1b[1;3r\x1b[5;1H123456", []bool{false, false, false, false, false}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			term := New(WithSize(5, 5))
			term.WriteString(filledFiveRows + c.input)
			if got := wrapFlags(term); !slices.Equal(got, c.want) {
				t.Errorf("wrapped = %v, want %v", got, c.want)
			}
		})
	}
}
