package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/ports"
)

// CatalogClient projects flowd products onto the Meta product catalogue.
// It implements ports.CatalogSync.
type CatalogClient struct {
	http       *http.Client
	baseURL    string
	apiVersion string
}

var _ ports.CatalogSync = (*CatalogClient)(nil)

func NewCatalogClient(baseURL, apiVersion string) *CatalogClient {
	return &CatalogClient{
		http:       &http.Client{Timeout: 30 * time.Second},
		baseURL:    baseURL,
		apiVersion: apiVersion,
	}
}

// UpsertItem creates a new catalogue item or updates an existing one when the
// product already has a MetaItemID. Returns the Meta item id (always populated
// after a successful create; unchanged after a successful update).
func (c *CatalogClient) UpsertItem(ctx context.Context, tenant *domain.Tenant, p *domain.Product) (string, error) {
	if tenant.WABA.CatalogID == "" {
		return "", fmt.Errorf("meta catalog: tenant has no catalog id")
	}
	if p.RetailerID == "" {
		return "", fmt.Errorf("meta catalog: product has no retailer id")
	}

	imageURL := ""
	if len(p.ImageURLs) > 0 {
		imageURL = p.ImageURLs[0]
	}
	form := url.Values{}
	form.Set("retailer_id", p.RetailerID)
	form.Set("name", p.Name)
	form.Set("description", p.Description)
	form.Set("price", strconv.FormatInt(p.PriceMinor, 10))
	form.Set("currency", p.Currency)
	form.Set("availability", p.Availability())
	if imageURL != "" {
		form.Set("image_url", imageURL)
	}

	var endpoint string
	if p.MetaItemID == "" {
		endpoint = fmt.Sprintf("%s/%s/%s/products", c.baseURL, c.apiVersion, tenant.WABA.CatalogID)
	} else {
		endpoint = fmt.Sprintf("%s/%s/%s", c.baseURL, c.apiVersion, p.MetaItemID)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBufferString(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+tenant.WABA.AccessToken)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("meta catalog upsert: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("meta catalog upsert: %d %s", resp.StatusCode, string(body))
	}

	var r struct {
		ID      string `json:"id"`
		Success bool   `json:"success"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return "", err
	}
	if r.ID != "" {
		return r.ID, nil
	}
	// Update endpoint returns {success:true} without an id; reuse the existing one.
	return p.MetaItemID, nil
}

// DeleteItem removes a catalogue item.
func (c *CatalogClient) DeleteItem(ctx context.Context, tenant *domain.Tenant, metaItemID string) error {
	if metaItemID == "" {
		return nil
	}
	endpoint := fmt.Sprintf("%s/%s/%s", c.baseURL, c.apiVersion, metaItemID)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tenant.WABA.AccessToken)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("meta catalog delete: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("meta catalog delete: %d %s", resp.StatusCode, string(body))
	}
	return nil
}
