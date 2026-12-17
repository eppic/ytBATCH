package ui

import "testing"

func TestReadableAccent(t *testing.T) {
	tests := []struct{ in, want uint32 }{
		{0x0078D4, 0x3192DC}, // value from the design
		{0xFFFFFF, 0xFFFFFF}, // already readable
	}
	for _, tt := range tests {
		got := readableAccent(rgb(tt.in))
		if got != rgb(tt.want) {
			t.Errorf("readableAccent(%06X) = %02X%02X%02X, want %06X", tt.in, got.R, got.G, got.B, tt.want)
		}
	}
}
