package agents

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// AAA-05: four Crockford characters are 19.8 bits, under the 20-bit floor NIST
// SP 800-63B §5.1.2.1 sets for look-up secrets, so a vanity code that short is
// rejected outright. The check runs before any database work.
func TestIssueSpecialRejectsLowEntropyCodes(t *testing.T) {
	s := &Service{}
	// The last one is 7 characters once the dash is stripped, which is what the
	// server actually hashes.
	for _, code := range []string{"ABC1", "AB-12", "ABCDEFG"} {
		_, err := s.IssueSpecial(context.Background(), uuid.New(), uuid.New(), code, 1, "", nil, nil)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%q: got %v, want ErrInvalidInput", code, err)
		}
	}
}
