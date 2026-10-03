package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"golang.org/x/oauth2/google"
)

// FCM sends through Firebase Cloud Messaging HTTP v1.
type FCM struct {
	project string
	client  *http.Client
}

// NewFCM reads a service-account JSON file. The path stays on the server.
func NewFCM(ctx context.Context, path string) (*FCM, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var meta struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, err
	}
	if meta.ProjectID == "" {
		return nil, fmt.Errorf("fcm credentials missing project_id")
	}
	conf, err := google.JWTConfigFromJSON(raw, "https://www.googleapis.com/auth/firebase.messaging")
	if err != nil {
		return nil, err
	}
	return &FCM{project: meta.ProjectID, client: conf.Client(ctx)}, nil
}

// Send posts one notification. Dead tokens return ErrDeadToken.
func (f *FCM) Send(ctx context.Context, token, title, body string, data map[string]string) error {
	payload := map[string]any{
		"message": map[string]any{
			"token": token,
			"notification": map[string]string{
				"title": title,
				"body":  body,
			},
			"data": data,
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	url := "https://fcm.googleapis.com/v1/projects/" + f.project + "/messages:send"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := f.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	resp, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	text := string(resp)
	if strings.Contains(text, "UNREGISTERED") || strings.Contains(text, "NOT_FOUND") {
		return ErrDeadToken
	}
	return fmt.Errorf("fcm status %d", res.StatusCode)
}
