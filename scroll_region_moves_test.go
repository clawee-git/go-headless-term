package headlessterm

import (
	"slices"
	"testing"
)

type cursorMoveCase struct {
	name  string
	input string
	row   int
	col   int
}

func runCursorMoveCases(t *testing.T, setup string, cases []cursorMoveCase, opts ...Option) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			term := New(append([]Option{WithSize(8, 10)}, opts...)...)
			term.WriteString(setup + c.input)
			if row, col := term.CursorPos(); row != c.row || col != c.col {
				t.Errorf("cursor = (%d, %d), want (%d, %d)", row, col, c.row, c.col)
			}
			if term.Rows() != 8 {
				t.Errorf("rows = %d, want 8", term.Rows())
			}
		})
	}
}

func TestScrollRegionMoveDown(t *testing.T) {
	runCursorMoveCases(t, "\x1b[3;6r", []cursorMoveCase{
		{"CUD from above the region", "\x1b[1;4H\x1b[99B", 5, 3},
		{"CUD from inside the region", "\x1b[4;4H\x1b[99B", 5, 3},
		{"CUD at the region's last row", "\x1b[6;4H\x1b[B", 5, 3},
		{"CUD below the region", "\x1b[7;4H\x1b[99B", 7, 3},
		{"CUD within the region", "\x1b[3;4H\x1b[2B", 4, 3},
		{"CUD from above, short of the region", "\x1b[1;4H\x1b[1B", 1, 3},
		{"VPR from above the region", "\x1b[1;4H\x1b[99e", 5, 3},
		{"VPR at the region's last row", "\x1b[6;4H\x1b[e", 5, 3},
		{"VPR below the region", "\x1b[7;4H\x1b[99e", 7, 3},
		{"CNL from above the region", "\x1b[1;4H\x1b[99E", 5, 0},
		{"CNL at the region's last row", "\x1b[6;4H\x1b[99E", 5, 0},
		{"CNL below the region", "\x1b[7;4H\x1b[99E", 7, 0},
	})
}

func TestScrollRegionMoveUp(t *testing.T) {
	runCursorMoveCases(t, "\x1b[3;6r", []cursorMoveCase{
		{"CUU from below the region", "\x1b[8;4H\x1b[99A", 2, 3},
		{"CUU from inside the region", "\x1b[5;4H\x1b[99A", 2, 3},
		{"CUU at the region's first row", "\x1b[3;4H\x1b[A", 2, 3},
		{"CUU above the region", "\x1b[2;4H\x1b[99A", 0, 3},
		{"CUU within the region", "\x1b[6;4H\x1b[2A", 3, 3},
		{"CUU from below, short of the region", "\x1b[8;4H\x1b[1A", 6, 3},
		{"CPL from below the region", "\x1b[8;4H\x1b[99F", 2, 0},
		{"CPL at the region's first row", "\x1b[3;4H\x1b[99F", 2, 0},
		{"CPL above the region", "\x1b[2;4H\x1b[99F", 0, 0},
	})
}

func TestScrollRegionAbsoluteRow(t *testing.T) {
	runCursorMoveCases(t, "\x1b[3;6r", []cursorMoveCase{
		{"CUP in origin mode past the region", "\x1b[?6h\x1b[99;4H", 5, 3},
		{"CUP in origin mode inside the region", "\x1b[?6h\x1b[2;4H", 3, 3},
		{"CUP in origin mode home", "\x1b[?6h\x1b[H", 2, 0},
		{"VPA in origin mode past the region", "\x1b[?6h\x1b[1;4H\x1b[99d", 5, 3},
		{"VPA in origin mode inside the region", "\x1b[?6h\x1b[1;4H\x1b[4d", 5, 3},
		{"CUP outside origin mode", "\x1b[99;4H", 7, 3},
		{"VPA outside origin mode", "\x1b[1;4H\x1b[99d", 7, 3},
		{"VPA outside origin mode above the region", "\x1b[8;4H\x1b[1d", 0, 3},
	})
}

func TestFullHeightRegionMoves(t *testing.T) {
	cases := []cursorMoveCase{
		{"CUD", "\x1b[2;4H\x1b[99B", 7, 3},
		{"VPR", "\x1b[2;4H\x1b[99e", 7, 3},
		{"CNL", "\x1b[2;4H\x1b[99E", 7, 0},
		{"CUU", "\x1b[7;4H\x1b[99A", 0, 3},
		{"CPL", "\x1b[7;4H\x1b[99F", 0, 0},
		{"CUP", "\x1b[99;4H", 7, 3},
		{"VPA", "\x1b[1;4H\x1b[99d", 7, 3},
		{"CUP in origin mode", "\x1b[?6h\x1b[99;4H", 7, 3},
	}
	t.Run("fixed size", func(t *testing.T) { runCursorMoveCases(t, "\x1b[r", cases) })
	t.Run("auto-resize", func(t *testing.T) { runCursorMoveCases(t, "\x1b[r", cases, WithAutoResize()) })
}

func TestScrollRegionOutputAfterMoveDown(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"CUD past the region", "\x1b[1;4r\x1b[99Bx\r\ny\r\nz"},
		{"CUP past the region in origin mode", "\x1b[1;4r\x1b[?6h\x1b[99;1Hx\r\ny\r\nz"},
	}
	want := []string{"c", "x", "y", "z", "e"}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			term, storage := newScrollbackTerm(5)
			term.WriteString(filledFiveRows + c.input)
			if got := screenText(term); !slices.Equal(got, want) {
				t.Errorf("screen = %q, want %q", got, want)
			}
			if storage.pushCount != 2 {
				t.Fatalf("scrollback pushes = %d, want 2", storage.pushCount)
			}
			if first, second := storage.Line(0)[0].Char, storage.Line(1)[0].Char; first != 'a' || second != 'b' {
				t.Errorf("pushed lines start with %q and %q, want 'a' and 'b'", first, second)
			}
		})
	}
}
