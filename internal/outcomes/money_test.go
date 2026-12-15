package outcomes

import "testing"

func TestParseMajorToMinor(t *testing.T) {
	cases := []struct {
		raw     string
		want    int64
		wantErr bool
	}{
		{"12500", 1250000, false},
		{"12,500", 1250000, false},
		{"12500.50", 1250050, false},
		{"12500.5", 1250050, false},
		{"0.01", 1, false},
		{"0", 0, false},
		{"", 0, false},
		{".75", 75, false},
		{"-250", -25000, false},
		{"12500.005", 0, true}, // a third decimal is a typing mistake, not a rounding job
		{"twelve", 0, true},
		{"12 500", 1250000, false},
	}
	for _, tc := range cases {
		got, err := ParseMajorToMinor(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%q should be refused, got %d", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%q = %d minor units, want %d", tc.raw, got, tc.want)
		}
	}
}

func TestFormatMinor(t *testing.T) {
	cases := map[int64]string{
		1250000: "12500.00",
		1250050: "12500.50",
		1:       "0.01",
		0:       "0.00",
		-25000:  "-250.00",
		99:      "0.99",
	}
	for minor, want := range cases {
		if got := FormatMinor(minor); got != want {
			t.Errorf("FormatMinor(%d) = %q, want %q", minor, got, want)
		}
	}
}

// Rounding is half away from zero, done in integers, and it is stated wherever
// a mean is shown.
func TestMeanRoundsHalfAwayFromZero(t *testing.T) {
	cases := []struct {
		name   string
		values []int64
		want   int64
		ok     bool
	}{
		{"empty is not nought", nil, 0, false},
		{"one value", []int64{1250000}, 1250000, true},
		{"exact", []int64{1000, 2000}, 1500, true},
		{"rounds up at a half", []int64{1000, 1001}, 1001, true},
		{"rounds up past a half", []int64{1000, 1001, 1001}, 1001, true},
		{"rounds down below a half", []int64{1000, 1000, 1001}, 1000, true},
		{"negative rounds away from zero", []int64{-1000, -1001}, -1001, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := MeanMinor(tc.values)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
			if ok && got != tc.want {
				t.Errorf("mean = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestMedian(t *testing.T) {
	cases := []struct {
		name   string
		values []int64
		want   int64
		ok     bool
	}{
		{"empty", nil, 0, false},
		{"odd", []int64{900000, 1250000, 1100000}, 1100000, true},
		{"even", []int64{900000, 1100000, 1250000, 1300000}, 1175000, true},
		{"one outlier does not move it", []int64{900000, 1000000, 1100000, 9000000, 1050000}, 1050000, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := MedianMinor(tc.values)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
			if ok && got != tc.want {
				t.Errorf("median = %d, want %d", got, tc.want)
			}
		})
	}
}

// A percentage over an empty denominator is not nought per cent and not a
// hundred per cent: there is no percentage. Everything that prints one has to
// be able to tell the difference.
func TestTenths(t *testing.T) {
	cases := []struct {
		num, den int
		want     int
		ok       bool
	}{
		{0, 0, 0, false},
		{3, 0, 0, false},
		{3, 4, 750, true},
		{1, 3, 333, true},
		{2, 3, 667, true},
		{4, 4, 1000, true},
		{0, 4, 0, true},
		{1, 7, 143, true},
		{1, 16, 63, true}, // 62.5 rounds half up to 62.5 -> 63 tenths
	}
	for _, tc := range cases {
		got, ok := Tenths(tc.num, tc.den)
		if ok != tc.ok {
			t.Errorf("Tenths(%d,%d) ok = %v, want %v", tc.num, tc.den, ok, tc.ok)
			continue
		}
		if ok && got != tc.want {
			t.Errorf("Tenths(%d,%d) = %d, want %d", tc.num, tc.den, got, tc.want)
		}
	}
	if got := FormatTenths(667); got != "66.7%" {
		t.Errorf("FormatTenths(667) = %q", got)
	}
	if got := FormatTenths(1000); got != "100.0%" {
		t.Errorf("FormatTenths(1000) = %q", got)
	}
}
