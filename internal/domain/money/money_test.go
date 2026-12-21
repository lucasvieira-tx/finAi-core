package money

import (
	"errors"
	"testing"
)

func TestParseValid(t *testing.T) {
	cases := map[string]int64{
		"45": 4500, "45,9": 4590, "45,90": 4590, "0,50": 50, ",50": 50,
		"1.234,56": 123456, "1234,56": 123456, "1.234": 123400, "1.234.567": 123456700,
		"45.90": 4590, "45.9": 4590, "R$ 10": 1000, "r$10,00": 1000, "R$1.000,00": 100000,
		"  7  ": 700, "100000000": MaxCents,
	}
	for in, want := range cases {
		got, err := Parse(in)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %d, %v; quer %d", in, got, err, want)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	cases := map[string]error{
		"":                     ErrEmpty,
		"R$":                   ErrEmpty,
		"abc":                  ErrInvalid,
		"45,":                  ErrInvalid,
		"45,999":               ErrInvalid,
		"1,2,3":                ErrInvalid,
		"1.23.456":             ErrInvalid,
		"12.34.56":             ErrInvalid,
		"1.2345":               ErrInvalid,
		"1.234,5.6":            ErrInvalid,
		"10k":                  ErrInvalid,
		"1e3":                  ErrInvalid,
		"-5":                   ErrNotPos,
		"0":                    ErrNotPos,
		"0,00":                 ErrNotPos,
		"100000001":            ErrTooLarge,
		"99999999999999999999": ErrTooLarge,
	}
	for in, want := range cases {
		_, err := Parse(in)
		if !errors.Is(err, want) {
			t.Errorf("Parse(%q) err = %v; quer %v", in, err, want)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := map[int64]string{
		0: "R$ 0,00", 5: "R$ 0,05", 4590: "R$ 45,90", 100000: "R$ 1.000,00",
		123456789: "R$ 1.234.567,89", -500: "-R$ 5,00",
	}
	for in, want := range cases {
		if got := Format(in); got != want {
			t.Errorf("Format(%d) = %q; quer %q", in, got, want)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	for _, c := range []int64{1, 99, 100, 4590, 123456, 99999999} {
		got, err := Parse(Format(c))
		if err != nil || got != c {
			t.Errorf("Parse(Format(%d)) = %d, %v", c, got, err)
		}
	}
}
