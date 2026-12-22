package money_test

import (
	"errors"
	"testing"

	"expim-analytics/internal/shared/apperr"
	"expim-analytics/internal/shared/money"
)

func TestParseRublesRoundTrip(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      money.Cents
		formatted string
		wantErr   bool
	}{
		{name: "integer rubles", input: "1500", want: 150000, formatted: "1 500,00"},
		{name: "comma decimal separator", input: "1 500,50", want: 150050, formatted: "1 500,50"},
		{name: "dot decimal separator", input: "1500.5", want: 150050, formatted: "1 500,50"},
		{name: "single fraction digit", input: "0.07", want: 7, formatted: "0,07"},
		{name: "zero amount", input: "0", want: 0, formatted: "0,00"},
		{name: "negative amount", input: "-12,34", want: -1234, formatted: "-12,34"},
		{name: "explicit plus sign", input: "+5", want: 500, formatted: "5,00"},
		{name: "max int64 cents", input: "92233720368547758,07", want: money.Cents(9223372036854775807), formatted: "92 233 720 368 547 758,07"},
		{name: "empty input", input: "", wantErr: true},
		{name: "not a number", input: "abc", wantErr: true},
		{name: "three fraction digits", input: "1,234", wantErr: true},
		{name: "duplicate separator", input: "1.2.3", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := money.ParseRubles(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseRubles(%q) = %d, want validation error", tt.input, got)
				}
				var typed *apperr.Error
				if !errors.As(err, &typed) || typed.Code != apperr.CodeValidation {
					t.Fatalf("ParseRubles(%q) error = %v, want validation error", tt.input, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseRubles(%q) unexpected error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("ParseRubles(%q) = %d, want %d", tt.input, got, tt.want)
			}
			if formatted := got.Format(); formatted != tt.formatted {
				t.Fatalf("Cents(%d).Format() = %q, want %q", got, formatted, tt.formatted)
			}
			if formatted := got.String(); formatted != tt.formatted {
				t.Fatalf("Cents(%d).String() = %q, want %q", got, formatted, tt.formatted)
			}
			roundTrip, err := money.ParseRubles(got.Format())
			if err != nil {
				t.Fatalf("ParseRubles(%q) round-trip error: %v", got.Format(), err)
			}
			if roundTrip != got {
				t.Fatalf("round-trip of %d = %d, want %d", got, roundTrip, got)
			}
		})
	}
}
