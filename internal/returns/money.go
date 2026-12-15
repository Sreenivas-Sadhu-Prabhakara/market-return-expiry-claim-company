package returns

import (
	"fmt"
	"math"
	"strings"
)

// Every amount in this tool is a whole number of minor units — paise in India,
// centavos in the Philippines — and never a binary float. A claim is money
// somebody is owed; a rate that cannot be held exactly is a rate that produces
// a figure the company's claims desk will dispute.
//
// The unit is part of the data model (every field is named ...Minor) and part
// of the interface (every figure is captured and shown with its currency), so
// there is no point at which "1250" might mean twelve and a half rupees to one
// side and a thousand two hundred and fifty to the other.

// Currency is the minor-unit currency of the register. Both markets this tool
// serves divide the major unit into a hundred minor units, so the arithmetic is
// identical and only the symbol and the name change.
type Currency string

const (
	INR Currency = "INR"
	PHP Currency = "PHP"
)

// ParseCurrency accepts the two codes this tool knows and refuses anything
// else rather than silently falling back to one of them.
func ParseCurrency(raw string) (Currency, error) {
	switch Currency(strings.ToUpper(strings.TrimSpace(raw))) {
	case INR:
		return INR, nil
	case PHP:
		return PHP, nil
	case "":
		return INR, nil
	}
	return "", fmt.Errorf("%q is not a currency this tool handles: use INR or PHP", raw)
}

// Symbol and MinorName are what the interface prints beside a figure.
func (c Currency) Symbol() string {
	if c == PHP {
		return "₱"
	}
	return "₹"
}

func (c Currency) MinorName() string {
	if c == PHP {
		return "centavos"
	}
	return "paise"
}

// MinorSingular is the name of one minor unit, for sentences like "rounded to
// the nearest whole paisa".
func (c Currency) MinorSingular() string {
	if c == PHP {
		return "centavo"
	}
	return "paisa"
}

// MaxQty, MaxRateMinor and MaxTaxRateBp are sanity caps. They exist so a
// mistyped figure is refused at the form instead of overflowing an int64 three
// screens later: the largest line this tool will accept is a million units at a
// hundred thousand rupees each taxed at a thousand per cent, which is already
// far outside anything an FMCG return looks like.
//
// They are chosen so that the one multiplication in this tool that could
// overflow cannot:
//
//	MaxQty * MaxRateMinor * MaxTaxRateBp = 1e6 * 1e7 * 1e5 = 1e18 < math.MaxInt64
//
// overflowGuard below asserts that at compile time, so lifting a cap without
// redoing the arithmetic stops the build rather than corrupting a claim total.
const (
	MaxQty       int64 = 1_000_000
	MaxRateMinor int64 = 10_000_000
	MaxTaxRateBp int64 = 100_000
)

// overflowGuard fails to compile if the caps stop fitting in an int64 with room
// for the intermediate product.
const overflowGuard = uint64(math.MaxInt64) - uint64(MaxQty)*uint64(MaxRateMinor)*uint64(MaxTaxRateBp)

// ParseMinor reads an amount typed in major units — "1250.75" — into whole
// minor units. It refuses more than two decimal places rather than rounding
// them away, because a third decimal in a rate means the operator has copied
// something this tool cannot hold exactly and they need to know that now.
//
// It is deliberately a string parser and not a float conversion: 1250.75 has no
// exact binary representation and reading it through a float64 is how a claim
// register ends up one paisa out on every tenth line.
func ParseMinor(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, " ", "")
	negative := false
	switch s[0] {
	case '-':
		negative, s = true, s[1:]
	case '+':
		s = s[1:]
	}
	whole, frac, hasFrac := strings.Cut(s, ".")
	if whole == "" && !hasFrac {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	if whole == "" {
		whole = "0"
	}
	if hasFrac {
		switch len(frac) {
		case 0:
			frac = "00"
		case 1:
			frac += "0"
		case 2:
		default:
			return 0, fmt.Errorf("%q has more than two decimal places; this tool keeps money in whole paise or centavos", raw)
		}
	} else {
		frac = "00"
	}
	var minor int64
	for _, part := range []string{whole, frac} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("%q is not an amount", raw)
			}
			if minor > (1<<62)/10 {
				return 0, fmt.Errorf("%q is too large an amount for this tool", raw)
			}
			minor = minor*10 + int64(r-'0')
		}
	}
	if negative {
		minor = -minor
	}
	return minor, nil
}

// FormatMinor renders whole minor units back as major units with two decimal
// places, with no currency symbol. The symbol is the interface's job.
func FormatMinor(minor int64) string {
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	return fmt.Sprintf("%s%d.%02d", sign, minor/100, minor%100)
}

// ParseRateBp reads a tax rate typed as a percentage — "18", "12.5" — into
// whole basis points, so 18% is 1800 bp and 0.5% is 50 bp. Two decimal places
// of a percentage is a hundredth of a basis point, which no rate uses, so more
// than two are refused.
func ParseRateBp(raw string) (int64, error) {
	minor, err := ParseMinor(raw)
	if err != nil {
		return 0, fmt.Errorf("%q is not a percentage", raw)
	}
	if minor < 0 {
		return 0, fmt.Errorf("%q is not a percentage: a tax rate cannot be negative", raw)
	}
	if minor > MaxTaxRateBp {
		return 0, fmt.Errorf("%s%% is beyond what this tool will accept as a tax rate", raw)
	}
	return minor, nil
}

// FormatRateBp renders basis points back as a percentage without trailing
// zeroes: 1800 becomes "18", 1250 becomes "12.5".
func FormatRateBp(bp int64) string {
	s := FormatMinor(bp)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// ROUNDING RULE, stated once and tested:
//
//	tax = round_half_up( taxable_minor * rate_bp / 10000 )
//
// Half a minor unit rounds AWAY FROM ZERO — 0.5 paise becomes 1 paisa, and
// -0.5 becomes -1 — so the rule is symmetric and a credit and its reversal
// cancel exactly. Nothing else in this tool divides: a line's taxable value is
// quantity times a rate per unit, which is exact, and a claim total is the sum
// of its lines, which is exact. Rounding happens once per line, on the tax, and
// nowhere else.
//
// This is the tool's own arithmetic convention. It is NOT a statement about how
// any tax authority requires a tax amount to be rounded on an invoice or a
// credit note — check that with your accountant; the figures the company puts
// on the credit note it actually issues are recorded here exactly as the
// company stated them, not recomputed.
func TaxOn(taxableMinor, rateBp int64) int64 {
	if rateBp == 0 || taxableMinor == 0 {
		return 0
	}
	return divRoundHalfAway(taxableMinor*rateBp, 10_000)
}

// divRoundHalfAway divides and rounds a half away from zero. The divisor is
// always positive here.
func divRoundHalfAway(n, d int64) int64 {
	if n < 0 {
		return -divRoundHalfAway(-n, d)
	}
	return (n + d/2) / d
}

// LineValue is the exact value of one return line: quantity times the rate per
// unit, plus tax at the rate the operator took off their own purchase invoice.
// Nothing here is derived from a rate this tool invented.
type LineValue struct {
	Qty          int64 `json:"qty"`
	RateMinor    int64 `json:"rateMinor"`
	TaxableMinor int64 `json:"taxableMinor"`
	TaxRateBp    int64 `json:"taxRateBp"`
	TaxMinor     int64 `json:"taxMinor"`
	TotalMinor   int64 `json:"totalMinor"`
}

// ValueLine prices one line. It validates the caps rather than trusting them,
// because this is the only multiplication in the tool that can overflow.
func ValueLine(qty, rateMinor, taxRateBp int64) (LineValue, error) {
	switch {
	case qty < 0:
		return LineValue{}, fmt.Errorf("a quantity of %d is not a quantity", qty)
	case qty > MaxQty:
		return LineValue{}, fmt.Errorf("a quantity of %d is beyond what this tool will accept on one line (the cap is %d)", qty, MaxQty)
	case rateMinor < 0:
		return LineValue{}, fmt.Errorf("a rate cannot be negative")
	case rateMinor > MaxRateMinor:
		return LineValue{}, fmt.Errorf("a rate of %s is beyond what this tool will accept on one line", FormatMinor(rateMinor))
	case taxRateBp < 0 || taxRateBp > MaxTaxRateBp:
		return LineValue{}, fmt.Errorf("a tax rate of %s%% is beyond what this tool will accept", FormatRateBp(taxRateBp))
	}
	taxable := qty * rateMinor
	tax := TaxOn(taxable, taxRateBp)
	return LineValue{
		Qty:          qty,
		RateMinor:    rateMinor,
		TaxableMinor: taxable,
		TaxRateBp:    taxRateBp,
		TaxMinor:     tax,
		TotalMinor:   taxable + tax,
	}, nil
}
