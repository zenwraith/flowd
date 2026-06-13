package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/zenwraith/flowd/internal/domain"
)

// ExchangeEmbeddedSignupCode swaps the short-lived code returned by Embedded
// Signup for a long-lived per-tenant access token.
func (c *Client) ExchangeEmbeddedSignupCode(ctx context.Context, appID, appSecret, code string) (string, error) {
	q := url.Values{}
	q.Set("client_id", appID)
	q.Set("client_secret", appSecret)
	q.Set("code", code)
	endpoint := fmt.Sprintf("%s/%s/oauth/access_token?%s", c.baseURL, c.apiVersion, q.Encode())

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("meta oauth: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("meta oauth: %d %s", resp.StatusCode, string(body))
	}
	var r struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return "", err
	}
	if r.AccessToken == "" {
		return "", fmt.Errorf("meta oauth: empty access_token in response")
	}
	return r.AccessToken, nil
}

// PhoneNumberInfo is the subset of phone-number metadata flowd persists.
type PhoneNumberInfo struct {
	DisplayPhoneNumber string
	VerifiedName       string
}

// GetPhoneNumberInfo fetches metadata for a WABA phone number using the
// tenant's access token.
func (c *Client) GetPhoneNumberInfo(ctx context.Context, phoneNumberID, accessToken string) (*PhoneNumberInfo, error) {
	endpoint := fmt.Sprintf("%s/%s/%s?fields=display_phone_number,verified_name",
		c.baseURL, c.apiVersion, phoneNumberID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("meta phone info: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("meta phone info: %d %s", resp.StatusCode, string(body))
	}
	var r struct {
		DisplayPhoneNumber string `json:"display_phone_number"`
		VerifiedName       string `json:"verified_name"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	return &PhoneNumberInfo{
		DisplayPhoneNumber: r.DisplayPhoneNumber,
		VerifiedName:       r.VerifiedName,
	}, nil
}

// GetWABACatalogID returns the first product catalog id linked to the WABA,
// or "" if none is linked.
func (c *Client) GetWABACatalogID(ctx context.Context, wabaID, accessToken string) (string, error) {
	endpoint := fmt.Sprintf("%s/%s/%s/product_catalogs", c.baseURL, c.apiVersion, wabaID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("meta catalog list: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("meta catalog list: %d %s", resp.StatusCode, string(body))
	}
	var r struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return "", err
	}
	if len(r.Data) == 0 {
		return "", nil
	}
	return r.Data[0].ID, nil
}

// SubmitTemplate submits a draft template to Meta for approval and returns
// the Meta template id and current approval status (lowercased).
func (c *Client) SubmitTemplate(ctx context.Context, tenant *domain.Tenant, t *domain.Template) (metaID, approvalStatus string, err error) {
	if tenant.WABA.WABAID == "" {
		return "", "", fmt.Errorf("meta templates: tenant has no waba id")
	}
	body := map[string]any{
		"name":     t.Name,
		"language": t.Language,
		"category": strings.ToUpper(string(t.Category)),
		"components": []any{
			map[string]any{"type": "BODY", "text": t.BodyText},
		},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", "", err
	}
	endpoint := fmt.Sprintf("%s/%s/%s/message_templates", c.baseURL, c.apiVersion, tenant.WABA.WABAID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tenant.WABA.AccessToken)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("meta templates: %w", err)
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return "", "", fmt.Errorf("meta templates: %d %s", resp.StatusCode, string(rb))
	}
	var r struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rb, &r); err != nil {
		return "", "", err
	}
	return r.ID, strings.ToLower(r.Status), nil
}
