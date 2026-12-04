package backend

import "testing"

func TestSensitiveContent(t *testing.T) {
	tests := []struct {
		name    string
		hint    uint32
		purpose uint32
		want    bool
	}{
		{"normal field", 0, 0, false},
		{"sensitive data only", 0x80, 0, false},
		{"latin only", 0x100, 0, false},
		{"hidden text", 0x40, 0, true},
		{"hidden text with other hints", 0x40 | 0x80 | 0x2, 0, true},
		{"password purpose", 0, 8, true},
		{"pin purpose", 0, 9, true},
		{"password purpose with hints", 0x80, 8, true},
		{"email purpose", 0, 6, false},
		{"digits purpose", 0, 2, false},
		{"terminal purpose", 0, 13, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SensitiveContent(tt.hint, tt.purpose); got != tt.want {
				t.Errorf("SensitiveContent(0x%x, %d) = %v, want %v", tt.hint, tt.purpose, got, tt.want)
			}
		})
	}
}
