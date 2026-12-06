package packages

import "testing"

func TestValidateWriteMinPrice(t *testing.T) {
	err := ValidateWrite(WriteInput{Name: "x", RateLimit: "1M/1M", PriceKobo: 4999, DurationSec: 60, SharedUsers: 1, ServiceType: "hotspot"})
	if err != ErrInvalidInput {
		t.Fatalf("want invalid for low price, got %v", err)
	}
	err = ValidateWrite(WriteInput{Name: "x", RateLimit: "1M/1M", PriceKobo: 5000, DurationSec: 60, SharedUsers: 1, ServiceType: "hotspot"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestValidateWriteRequiresAtLeastOneSimultaneousDevice(t *testing.T) {
	err := ValidateWrite(WriteInput{Name: "x", RateLimit: "1M/1M", PriceKobo: 5000, DurationSec: 60, SharedUsers: 0, ServiceType: "hotspot"})
	if err != ErrInvalidInput {
		t.Fatalf("zero shared_users must be invalid, got %v", err)
	}
}
