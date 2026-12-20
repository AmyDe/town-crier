package profiles

import (
	"errors"
	"testing"
)

func TestNormalizeExcludedDomain(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in      string
		want    string
		invalid bool
	}{
		{in: "Example.COM", want: "example.com"},
		{in: "  @test.example.co.uk ", want: "test.example.co.uk"},
		{in: "", invalid: true},
		{in: "localhost", invalid: true},
		{in: "a@example.com", invalid: true},
		{in: "exa mple.com", invalid: true},
		{in: "-bad.example.com", invalid: true},
		{in: "example..com", invalid: true},
		{in: "example.com.", invalid: true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			t.Parallel()
			got, err := NormalizeExcludedDomain(tc.in)
			if tc.invalid {
				if !errors.Is(err, ErrInvalidDomain) {
					t.Fatalf("err = %v, want ErrInvalidDomain", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
