package outcomes

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Money here is an integer count of minor units — paise in India, centavos in
// the Philippines — and never a binary float. A monthly salary of ₹12,500 is
// stored as 1250000 and that is the only number the tool does arithmetic on.
// The unit is part of the data model (every field is named ...Minor), part of
// the API, part of the CSV column heading and part of the interface, because a
// salary figure whose unit is implicit is a salary figure somebody will read
// as rupees when it is paise.
//
// Both markets this tool serves have a minor unit of one hundredth, so the
// factor is a constant rather than a per-currency table.
const MinorUnitsPerMajor int64 = 100

// ParseMajorToMinor reads an amount typed in major units — "12500", "12500.50",
// "12,500" — and returns minor units exactly, with no float anywhere in the
// path. More than two decimal places is an error rather than a silent rounding,
// because a salary typed with three decimals is a typing mistake and quietly
// dropping the third digit hides it.
func ParseMajorToMinor(raw string) (int64, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(raw), ",", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	if cleaned == "" {
		return 0, nil
	}
	negative := false
	switch cleaned[0] {
	case '-':
		negative, cleaned = true, cleaned[1:]
	case '+':
		cleaned = cleaned[1:]
	}
	whole, frac, hasFrac := strings.Cut(cleaned, ".")
	if whole == "" {
		whole = "0"
	}
	units, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	var minor int64
	if hasFrac {
		if len(frac) > 2 {
			return 0, fmt.Errorf("%q has more than two decimal places; a salary is whole minor units", raw)
		}
		padded := frac + strings.Repeat("0", 2-len(frac))
		minor, err = strconv.ParseInt(padded, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%q is not an amount", raw)
		}
	}
	total := units*MinorUnitsPerMajor + minor
	if negative {
		total = -total
	}
	return total, nil
}

// FormatMinor renders minor units back as major units with two decimal places,
// for a CSV cell or a label. It is a string operation on an integer, not a
// division into a float.
func FormatMinor(minor int64) string {
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	return fmt.Sprintf("%s%d.%02d", sign, minor/MinorUnitsPerMajor, minor%MinorUnitsPerMajor)
}

// MeanMinor is the arithmetic mean of a set of salaries in minor units.
//
// Rounding is half away from zero, to the nearest whole minor unit, done in
// integers: the three salaries 1000, 1001 and 1001 average to 1000.67 minor
// units and are reported as 1001. ok is false for an empty set — the caller
// must say "no salaries recorded" rather than print a mean of zero, because a
// zero average salary reads as a finding and is in fact an absence of data.
func MeanMinor(values []int64) (mean int64, ok bool) {
	if len(values) == 0 {
		return 0, false
	}
	var total int64
	for _, v := range values {
		total += v
	}
	n := int64(len(values))
	negative := total < 0
	if negative {
		total = -total
	}
	mean = (total*2 + n) / (n * 2) // half away from zero
	if negative {
		mean = -mean
	}
	return mean, true
}

// MedianMinor is the median salary in minor units. With an even count it is the
// mean of the two middle values, rounded the same way as MeanMinor. The median
// is the figure worth reading on a small cohort, where one trainee placed as a
// supervisor pulls the average away from what the rest were offered.
func MedianMinor(values []int64) (median int64, ok bool) {
	if len(values) == 0 {
		return 0, false
	}
	sorted := append([]int64(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid], true
	}
	return MeanMinor([]int64{sorted[mid-1], sorted[mid]})
}

// Tenths is a percentage in tenths of a percent — 834 is 83.4% — worked out in
// integers and rounded half up. Percentages of counts are reported this way so
// that the figure in the dashboard, the figure in the CSV and the figure in a
// test are the same number, with no float formatting between them.
//
// ok is false when the denominator is nought. That is not nought per cent: it
// is "nobody is in this count yet", and every caller is expected to print those
// as different things. A retention rate over an empty denominator that renders
// as 0% or as 100% is the single most dangerous bug this tool could have.
func Tenths(numerator, denominator int) (tenths int, ok bool) {
	if denominator <= 0 {
		return 0, false
	}
	return (numerator*1000*2 + denominator) / (denominator * 2), true
}

// FormatTenths renders tenths of a percent as "83.4%".
func FormatTenths(tenths int) string {
	sign := ""
	if tenths < 0 {
		sign, tenths = "-", -tenths
	}
	return fmt.Sprintf("%s%d.%d%%", sign, tenths/10, tenths%10)
}
