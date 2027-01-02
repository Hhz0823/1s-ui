package migration

import "testing"

func TestCompareMigrationVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.5.1", "1.5.2", -1},
		{"1.5.2", "1.5.2", 0},
		{"1.9.1-preview.2", "1.5.2", 1},
		{"1.10.0", "1.5.2", 1},
		{"1.8.0Q1", "1.5.2", 1},
		{"v1.10.2", "1.9.9", 1},
		{"2.0.0", "1.10.0", 1},
	}
	for _, tc := range cases {
		if got := compareMigrationVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("compareMigrationVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
