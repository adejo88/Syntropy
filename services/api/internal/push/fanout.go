package push

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
)

var ErrDeadToken = errors.New("dead token")

type Sender interface {
	Send(ctx context.Context, token, title, body string, data map[string]string) error
}

type Notice struct {
	SiteID     string `json:"site_id"`
	SiteName   string `json:"site_name"`
	RouterID   string `json:"router_id"`
	RouterName string `json:"router_name"`
	Transition string `json:"transition"`
}

func (s *Service) Deliver(ctx context.Context, orgID uuid.UUID, payload []byte, sender Sender) error {
	var notice Notice
	if err := json.Unmarshal(payload, &notice); err != nil {
		return err
	}
	devices, err := s.ListByOrg(ctx, orgID)
	if err != nil {
		return err
	}
	return Fanout(ctx, devices, notice, sender, func(id uuid.UUID) {
		_ = s.DeleteToken(ctx, id)
	})
}

// Fanout sends one notice. A dead token is dropped and the rest continue.
func Fanout(ctx context.Context, devices []Device, notice Notice, sender Sender, drop func(uuid.UUID)) error {
	body := notice.SiteName + ": " + notice.RouterName + " is offline."
	if notice.Transition == "back" {
		body = notice.SiteName + ": " + notice.RouterName + " is back online."
	}
	data := map[string]string{"site_id": notice.SiteID, "transition": notice.Transition}
	var sendErr error
	for _, device := range devices {
		err := sender.Send(ctx, device.Token, "Syntropy Pulse", body, data)
		if errors.Is(err, ErrDeadToken) {
			if drop != nil {
				drop(device.ID)
			}
			continue
		}
		if err != nil && sendErr == nil {
			sendErr = err
		}
	}
	return sendErr
}
