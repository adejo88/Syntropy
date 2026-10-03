package push

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type deadSender struct{ calls int }

func (d *deadSender) Send(ctx context.Context, token, title, body string, data map[string]string) error {
	d.calls++
	if token == "dead" {
		return ErrDeadToken
	}
	return errors.New("later")
}

func TestDeadTokenIsDroppedAndTheRestContinue(t *testing.T) {
	deadID := uuid.New()
	liveID := uuid.New()
	sender := &deadSender{}
	var dropped []uuid.UUID
	err := Fanout(context.Background(), []Device{
		{ID: deadID, Token: "dead"},
		{ID: liveID, Token: "live"},
	}, Notice{SiteID: "site-1", SiteName: "Shop", RouterName: "Edge", Transition: "down"}, sender, func(id uuid.UUID) {
		dropped = append(dropped, id)
	})
	if err == nil || err.Error() != "later" {
		t.Fatalf("err %v", err)
	}
	if sender.calls != 2 || len(dropped) != 1 || dropped[0] != deadID {
		t.Fatalf("calls %d dropped %v", sender.calls, dropped)
	}
}
