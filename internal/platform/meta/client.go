package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/ports"
)

// Client is the WhatsApp Cloud API client. It implements ports.Messenger.
type Client struct {
	http       *http.Client
	baseURL    string
	apiVersion string
	tr         Translator
}

// compile-time check that Client satisfies the Messenger port.
var _ ports.Messenger = (*Client)(nil)

// NewClient builds a Cloud API client. baseURL is typically
// https://graph.facebook.com and apiVersion something like "v21.0".
func NewClient(baseURL, apiVersion string) *Client {
	return &Client{
		http:       &http.Client{Timeout: 15 * time.Second},
		baseURL:    baseURL,
		apiVersion: apiVersion,
	}
}

// Send delivers a reply via POST /{phone-number-id}/messages and returns the
// platform message id. The tenant's (decrypted) access token authorises the call.
func (c *Client) Send(ctx context.Context, tenant *domain.Tenant, reply domain.SystemReply) (string, error) {
	if tenant == nil || tenant.WABA.PhoneNumberID == "" {
		return "", fmt.Errorf("meta: tenant has no phone number id")
	}

	payload := c.tr.Outbound(reply)
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("meta: marshal send request: %w", err)
	}

	url := fmt.Sprintf("%s/%s/%s/messages", c.baseURL, c.apiVersion, tenant.WABA.PhoneNumberID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tenant.WABA.AccessToken)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("meta: send request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("meta: send rejected (%d): %s", resp.StatusCode, string(body))
	}

	var sr SendResponse
	if err := json.Unmarshal(body, &sr); err != nil {
		return "", fmt.Errorf("meta: decode send response: %w", err)
	}
	if len(sr.Messages) == 0 {
		return "", fmt.Errorf("meta: send response carried no message id")
	}
	return sr.Messages[0].ID, nil
}
