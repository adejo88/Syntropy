package restore

import "testing"

func TestRedeemRejectsEmptyToken(t *testing.T) {
	s := NewService(nil)
	_, err := s.Redeem(t.Context(), "", "")
	if err != ErrInvalidInput {
		t.Fatalf("got %v", err)
	}
}
