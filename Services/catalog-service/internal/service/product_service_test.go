package service

import "testing"

func TestNormalizeCurrency(t *testing.T) {
	tests := []struct {
		value   string
		want    string
		wantErr bool
	}{
		{value: "", want: "INR"},
		{value: "usd", want: "USD"},
		{value: "INR", want: "INR"},
		{value: "US", wantErr: true},
		{value: "ZZZ", wantErr: true},
	}
	for _, test := range tests {
		got, err := normalizeCurrency(test.value)
		if test.wantErr {
			if err == nil {
				t.Fatalf("normalizeCurrency(%q) error = nil", test.value)
			}
			continue
		}
		if err != nil {
			t.Fatalf("normalizeCurrency(%q) error = %v", test.value, err)
		}
		if got != test.want {
			t.Fatalf("normalizeCurrency(%q) = %q, want %q", test.value, got, test.want)
		}
	}
}
