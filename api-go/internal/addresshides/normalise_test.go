package addresshides_test

import (
	"errors"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/addresshides"
)

func TestNormalisePostcode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in, want string
		err      error
	}{
		{"AB1 2CD", "ab1 2cd", nil},
		{"ab12cd", "ab1 2cd", nil},
		{"  Ab1   2cD ", "ab1 2cd", nil},
		{"A1 2BC", "a1 2bc", nil},
		{"AB12 3CD", "ab12 3cd", nil},
		{"A1B 2CD", "a1b 2cd", nil},
		{"", "", addresshides.ErrInvalidPostcode},
		{"AB1", "", addresshides.ErrInvalidPostcode},
		{"12345", "", addresshides.ErrInvalidPostcode},
		{"AB1 2CD extra", "", addresshides.ErrInvalidPostcode},
		{"AB1-2CD", "", addresshides.ErrInvalidPostcode},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			got, err := addresshides.NormalisePostcode(tt.in)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNormaliseNumber(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in, want string
		err      error
	}{
		{"22", "22", nil},
		{" 22A ", "22a", nil},
		{"1234", "1234", nil},
		{"", "", addresshides.ErrInvalidNumber},
		{"12345", "", addresshides.ErrInvalidNumber},
		{"22-24", "", addresshides.ErrInvalidNumber},
		{"22ab", "", addresshides.ErrInvalidNumber},
		{"A", "", addresshides.ErrInvalidNumber},
		{"Flat 2", "", addresshides.ErrInvalidNumber},
		{"22 a", "", addresshides.ErrInvalidNumber},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			got, err := addresshides.NormaliseNumber(tt.in)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
