package version

import "testing"

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.4.0", "1.3.4", 1},
		{"v1.4.0", "1.4.0", 0},
		{"1.3.4", "1.4.0", -1},
		{"2.0.0", "1.9.9", 1},
		{"1.4.1-beta", "1.4.0", 1},
	}
	for _, tc := range cases {
		if got := CompareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
