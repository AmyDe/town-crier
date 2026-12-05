package tagging

import "testing"

func TestRedact_Postcodes(t *testing.T) {
	t.Parallel()

	tests := []struct{ in, want string }{
		{"SW1A 1AA", "[address]"},
		{"sw1a1aa", "[address]"},
		{"M1 1AE", "[address]"},
		{"Land at M1 1AE for housing", "Land at [address] for housing"},
		{"SW1A 1AA and M1 1AE", "[address] and [address]"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()

			if got := Redact(tt.in); got != tt.want {
				t.Errorf("Redact(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRedact_NumberedAddresses(t *testing.T) {
	t.Parallel()

	tests := []struct{ in, want string }{
		{"12 High Street", "[address]"},
		{"3-5 Mill Lane", "[address]"},
		{"3 - 5 Mill Lane", "[address]"},
		{"14A Church Road", "[address]"},
		{"12A, High Street", "[address]"},
		{"12 St. John's Road", "[address]"},
		{"Extension at 12 high street.", "Extension at [address]."},
		{"7 St Mary's Church Close", "[address]"},
		{"12 High Street, M1 1AE", "[address], [address]"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()

			if got := Redact(tt.in); got != tt.want {
				t.Errorf("Redact(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRedact_LeavesWorkDescriptionsUnchanged(t *testing.T) {
	t.Parallel()

	for _, in := range []string{
		"Erection of 2 dwellings",
		"single storey rear extension",
		"Installation of 14 solar panels",
		"Works to the High Street elevation",
		"",
	} {
		t.Run(in, func(t *testing.T) {
			t.Parallel()

			if got := Redact(in); got != in {
				t.Errorf("Redact(%q) = %q, want it unchanged", in, got)
			}
		})
	}
}

func TestRedact_IsIdempotent(t *testing.T) {
	t.Parallel()

	for _, in := range []string{
		"12 High Street, SW1A 1AA",
		"1 2 Mill Lane 3 Park Road",
		"Erection of 2 dwellings and new drive at 3-5 Mill Lane M1 1AE",
		"[address] 4 Church Road",
		"12A, High Street and 12 St. John's Road",
	} {
		t.Run(in, func(t *testing.T) {
			t.Parallel()

			once := Redact(in)
			if twice := Redact(once); twice != once {
				t.Errorf("Redact(Redact(%q)) = %q, want %q", in, twice, once)
			}
		})
	}
}
