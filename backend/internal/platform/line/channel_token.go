package line

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// VerifyChannelAccessToken checks that the Messaging API token belongs to the configured channel.
func VerifyChannelAccessToken(ctx context.Context, client *http.Client, token, channelID string) error {
	form := url.Values{"access_token": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.line.me/v2/oauth/verify", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return errors.New("LINE Messaging API token verification failed")
	}
	var verified struct {
		ClientID string `json:"client_id"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&verified); err != nil {
		return errors.New("invalid LINE token verification response")
	}
	if verified.ClientID != channelID {
		return errors.New("LINE Messaging API token belongs to a different channel")
	}
	return nil
}
