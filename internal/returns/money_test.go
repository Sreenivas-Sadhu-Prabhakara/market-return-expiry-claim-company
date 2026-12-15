package returns

import "testing"

func TestParseMinorExact(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"", 0},
		{"0", 0},
		{"1", 100},
		{"25", 2500},
		{"25.5", 2550},
		{"25.50", 2550},
		{"0.01", 1},
		{"0.1", 10},
		{".5", 50},
		{"1,234.56", 123456},
		{"-12.34", -1234},
		{"+12.34", 1234},
		// The classic float casualty: 0.1 + 0.2 and 1250.75 both land exactly.
		{"1250.75", 125075},
		{"0.07", 7},
	}
	for _, c := range cases {
		got, err := ParseMinor(c.in)
		if err != nil {
			t.Fatalf("ParseMinor(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("ParseMinor(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseMinorRefusesWhatItCannotHold(t *testing.T) {
	for _, in := range []string{"1.234", "12.3456", "abc", "1.2.3", "12a", "₹12"} {
		if got, err := ParseMinor(in); err == nil {
			t.Errorf("ParseMinor(%q) = %d, want an error: a third decimal place means the operator copied something this tool cannot hold", in, got)
		}
	}
}

func TestFormatMinorRoundTrips(t *testing.T) {
	for _, minor := range []int64{0, 1, 99, 100, 2550, 125075, -1234} {
		back, err := ParseMinor(FormatMinor(minor))
		if err != nil {
			t.Fatalf("FormatMinor(%d) = %q did not parse back: %v", minor, FormatMinor(minor), err)
		}
		if back != minor {
			t.Errorf("round trip of %d gave %d via %q", minor, back, FormatMinor(minor))
		}
	}
	if got := FormatMinor(7); got != "0.07" {
		t.Errorf("FormatMinor(7) = %q, want 0.07", got)
	}
	if got := FormatMinor(-5); got != "-0.05" {
		t.Errorf("FormatMinor(-5) = %q, want -0.05", got)
	}
}

// TestTaxOnRoundingRule pins the stated rule: round half AWAY FROM ZERO, once
// per line, on the tax only.
func TestTaxOnRoundingRule(t *testing.T) {
	cases := []struct {
		taxable int64
		bp      int64
		want    int64
		why     string
	}{
		{0, 1800, 0, "nothing taxed is nothing"},
		{10000, 0, 0, "a zero rate adds nothing"},
		{10000, 1800, 1800, "18% of 100.00 is exactly 18.00"},
		{10000, 1250, 1250, "12.5% of 100.00 is exactly 12.50"},
		// 3 paise at 18% = 0.54 paise -> rounds down to 1? 3*1800 = 5400;
		// 5400/10000 = 0.54 -> 1 (half away from zero rounds .54 up normally
		// via +d/2 = 5400+5000 = 10400/10000 = 1).
		{3, 1800, 1, "0.54 of a paisa rounds to 1"},
		{1, 1800, 0, "0.18 of a paisa rounds to 0"},
		// exactly a half: 5000 bp of 1 paisa = 0.5 paise -> away from zero = 1
		{1, 5000, 1, "exactly half a paisa rounds away from zero"},
		{3, 5000, 2, "1.5 paise rounds to 2, away from zero"},
		{-1, 5000, -1, "the rule is symmetric: minus half goes to minus one"},
		{-3, 5000, -2, "minus 1.5 goes to minus 2"},
		{114000, 1200, 13680, "12% of 1140.00 is exactly 136.80"},
	}
	for _, c := range cases {
		if got := TaxOn(c.taxable, c.bp); got != c.want {
			t.Errorf("TaxOn(%d, %dbp) = %d, want %d — %s", c.taxable, c.bp, got, c.want, c.why)
		}
	}
}

// TestTaxRoundingIsSymmetric: a credit and its exact reversal must cancel, or a
// claim and the credit note against it will never agree to the paisa.
func TestTaxRoundingIsSymmetric(t *testing.T) {
	for taxable := int64(-200); taxable <= 200; taxable++ {
		for _, bp := range []int64{0, 50, 500, 1200, 1800, 2800, 9999} {
			if TaxOn(taxable, bp) != -TaxOn(-taxable, bp) {
				t.Fatalf("TaxOn is not symmetric at taxable=%d bp=%d: %d vs %d", taxable, bp, TaxOn(taxable, bp), -TaxOn(-taxable, bp))
			}
		}
	}
}

func TestValueLineIsExact(t *testing.T) {
	v, err := ValueLine(24, 2500, 1800)
	if err != nil {
		t.Fatalf("ValueLine: %v", err)
	}
	if v.TaxableMinor != 60000 {
		t.Errorf("24 packs at 25.00 = %d minor units, want 60000", v.TaxableMinor)
	}
	if v.TaxMinor != 10800 {
		t.Errorf("18%% of 600.00 = %d, want 10800", v.TaxMinor)
	}
	if v.TotalMinor != 70800 {
		t.Errorf("total = %d, want 70800", v.TotalMinor)
	}
}

func TestValueLineRefusesAbsurdInput(t *testing.T) {
	for _, c := range []struct{ qty, rate, bp int64 }{
		{-1, 100, 1800},
		{MaxQty + 1, 100, 1800},
		{1, -1, 1800},
		{1, MaxRateMinor + 1, 1800},
		{1, 100, -1},
		{1, 100, MaxTaxRateBp + 1},
	} {
		if _, err := ValueLine(c.qty, c.rate, c.bp); err == nil {
			t.Errorf("ValueLine(%d, %d, %d) was accepted; the caps exist so a typo cannot overflow an int64", c.qty, c.rate, c.bp)
		}
	}
}

// TestValueLineCannotOverflow prices the largest line the caps allow and checks
// that it is still arithmetically sane. This is the only multiplication in the
// tool that could overflow, so the corner is tested rather than reasoned about.
func TestValueLineCannotOverflow(t *testing.T) {
	v, err := ValueLine(MaxQty, MaxRateMinor, MaxTaxRateBp)
	if err != nil {
		t.Fatalf("the largest line the caps allow should price: %v", err)
	}
	if v.TaxableMinor != MaxQty*MaxRateMinor {
		t.Errorf("taxable = %d, want %d", v.TaxableMinor, MaxQty*MaxRateMinor)
	}
	if v.TaxMinor <= 0 || v.TotalMinor <= v.TaxableMinor {
		t.Fatalf("the biggest priced line overflowed: taxable %d, tax %d, total %d", v.TaxableMinor, v.TaxMinor, v.TotalMinor)
	}
	if want := v.TaxableMinor * MaxTaxRateBp / 10_000; v.TaxMinor != want {
		t.Errorf("tax on the biggest line = %d, want %d", v.TaxMinor, want)
	}
}

func TestParseRateBp(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int64
	}{{"18", 1800}, {"12.5", 1250}, {"0", 0}, {"0.5", 50}, {"28", 2800}} {
		got, err := ParseRateBp(c.in)
		if err != nil {
			t.Fatalf("ParseRateBp(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("ParseRateBp(%q) = %d, want %d", c.in, got, c.want)
		}
	}
	for _, in := range []string{"-5", "1000000", "eighteen"} {
		if _, err := ParseRateBp(in); err == nil {
			t.Errorf("ParseRateBp(%q) was accepted", in)
		}
	}
	if got := FormatRateBp(1800); got != "18" {
		t.Errorf("FormatRateBp(1800) = %q, want 18", got)
	}
	if got := FormatRateBp(1250); got != "12.5" {
		t.Errorf("FormatRateBp(1250) = %q, want 12.5", got)
	}
}

func TestParseCurrency(t *testing.T) {
	if c, err := ParseCurrency("php"); err != nil || c != PHP {
		t.Errorf("ParseCurrency(php) = %v, %v", c, err)
	}
	if c, err := ParseCurrency(""); err != nil || c != INR {
		t.Errorf("an empty currency should default to INR, got %v %v", c, err)
	}
	if _, err := ParseCurrency("USD"); err == nil {
		t.Error("ParseCurrency(USD) was accepted; this tool only holds the two markets' currencies")
	}
	if PHP.MinorName() != "centavos" || INR.MinorName() != "paise" {
		t.Error("the minor unit must be named in the data model, not assumed")
	}
}
