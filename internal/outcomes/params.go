package outcomes

import (
	"fmt"
	"strings"
)

// Every adjustable figure in this tool is in this file, and there are only
// three of them. That is deliberate.
//
// This tool encodes NO scheme threshold of any kind: no required placement
// rate, no minimum retention percentage, no tranche split, no reporting
// deadline, no form number. Those are set by the guidelines of the scheme you
// are under and they change; a number invented here would be worse than no
// number, because it would look authoritative in a report. The tool counts what
// you recorded and shows its working. Deciding whether that satisfies your
// scheme is yours, against the guidelines in force.

const (
	// DefaultRetentionWindowMonths is the three-month mark this tool tracks,
	// measured from the day the trainee JOINED, never from the offer date.
	// Three months is the window in common use in skilling outcome reporting
	// and the one this tool was asked for; it is not quoted from any
	// instrument, so it is a setting rather than a constant in the arithmetic.
	DefaultRetentionWindowMonths = 3

	// DefaultCheckInLeadDays is how far ahead of the mark a check-in appears
	// on the due list. This tool's own convention: enough notice to reach
	// somebody who does not answer the first time.
	DefaultCheckInLeadDays = 7

	// MaxRetentionWindowMonths bounds the setting so a typing slip cannot put
	// every mark beyond any date a provider will ever ask about.
	MaxRetentionWindowMonths = 60
)

// Market is the country whose scheme the provider reports under. It selects the
// currency, the country calling code used when a mobile number is typed in
// national form, and the body named in the report banner — nothing else. No
// rule in this tool differs by market.
type Market string

const (
	India       Market = "IN"
	Philippines Market = "PH"
)

// Label is the market's name as it appears in the interface.
func (m Market) Label() string {
	switch m {
	case India:
		return "India (NSDC / PMKVY and other MSDE schemes)"
	case Philippines:
		return "Philippines (TESDA)"
	}
	return string(m)
}

// Currency is the ISO code of the market's money. Both markets' minor unit is
// one hundredth of the major unit; see MinorUnitsPerMajor.
func (m Market) Currency() string {
	switch m {
	case India:
		return "INR"
	case Philippines:
		return "PHP"
	}
	return ""
}

// MinorUnitName is what one hundredth of the currency is called, printed beside
// every salary figure so nobody reads paise as rupees.
func (m Market) MinorUnitName() string {
	switch m {
	case India:
		return "paise"
	case Philippines:
		return "centavos"
	}
	return "minor units"
}

// CallingCode is the ITU country calling code, used only to complete a mobile
// number that was typed without one. The tool says in the prepared message that
// it did so, because a number completed with the wrong code reaches nobody.
func (m Market) CallingCode() string {
	switch m {
	case India:
		return "91"
	case Philippines:
		return "63"
	}
	return ""
}

// ReportingBody is named in the report banner so it is obvious which authority's
// current requirements the layout has to be checked against.
func (m Market) ReportingBody() string {
	switch m {
	case India:
		return "NSDC"
	case Philippines:
		return "TESDA"
	}
	return "your scheme authority"
}

// AllMarkets is the order the interface lists them in.
func AllMarkets() []Market { return []Market{India, Philippines} }

// ParseMarket reads a market code from the interface or a data file.
func ParseMarket(raw string) (Market, error) {
	switch Market(strings.ToUpper(strings.TrimSpace(raw))) {
	case India:
		return India, nil
	case Philippines:
		return Philippines, nil
	case "":
		return India, nil
	}
	return "", fmt.Errorf("%q is not a market: use IN or PH", raw)
}

// Settings are the provider's own, saved beside the register. They are not
// register entries: changing the provider's name does not change what happened
// to anybody, so they are ordinary editable settings. The retention window is
// the one setting that changes arithmetic, and every outcome the tool reports
// states the window it was worked out with.
type Settings struct {
	ProviderName          string `json:"providerName"`
	CentreName            string `json:"centreName"`
	Market                Market `json:"market"`
	RetentionWindowMonths int    `json:"retentionWindowMonths"`
	CheckInLeadDays       int    `json:"checkInLeadDays"`
}

// DefaultSettings is what a fresh data file starts with.
func DefaultSettings() Settings {
	return Settings{
		Market:                India,
		RetentionWindowMonths: DefaultRetentionWindowMonths,
		CheckInLeadDays:       DefaultCheckInLeadDays,
	}
}

// Validate refuses settings the arithmetic cannot run on, rather than clamping
// them silently.
func (s Settings) Validate() error {
	if _, err := ParseMarket(string(s.Market)); err != nil {
		return err
	}
	if s.RetentionWindowMonths < 1 || s.RetentionWindowMonths > MaxRetentionWindowMonths {
		return fmt.Errorf("the retention window is %d months; it has to be between 1 and %d",
			s.RetentionWindowMonths, MaxRetentionWindowMonths)
	}
	if s.CheckInLeadDays < 0 || s.CheckInLeadDays > 365 {
		return fmt.Errorf("the check-in lead is %d days; it has to be between 0 and 365", s.CheckInLeadDays)
	}
	return nil
}

// Normalise fills in anything a hand-edited data file left out.
func (s Settings) Normalise() Settings {
	if s.Market == "" {
		s.Market = India
	}
	if s.RetentionWindowMonths <= 0 {
		s.RetentionWindowMonths = DefaultRetentionWindowMonths
	}
	if s.CheckInLeadDays < 0 {
		s.CheckInLeadDays = DefaultCheckInLeadDays
	}
	s.ProviderName = strings.TrimSpace(s.ProviderName)
	s.CentreName = strings.TrimSpace(s.CentreName)
	return s
}
