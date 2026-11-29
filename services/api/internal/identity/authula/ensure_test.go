package authula

import (
	"context"
	"errors"
	"testing"

	"github.com/salanium/syntropy/services/api/internal/identity"
)

func TestEnsureAccountUnavailableWithoutClient(t *testing.T) {
	var opened *Instance
	_, err := opened.EnsureAccount(context.Background(), "staff@example.com", "password-ok")
	if !errors.Is(err, identity.ErrProviderUnavailable) {
		t.Fatal(err)
	}
}
