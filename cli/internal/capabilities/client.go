// Package capabilities crawls the public AWS Builder Center capabilities API
// (https://builder.aws.com/build/capabilities/explore). The API is
// undocumented, so every response is parsed defensively and a short crawl is
// an error rather than silently partial data.
package capabilities

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	DefaultBaseURL = "https://prod.capabilities.builder.aws.com"
	maxBodyBytes   = 32 << 20
	pageSize       = "1000"
	// maxPages stops a crawl that keeps returning tokens, such as an endpoint
	// without totalCount. The largest real endpoint needs about 21 pages.
	maxPages = 200
)

// Item endpoints, in the order they are crawled.
const (
	EndpointServices       = "services-availability"
	EndpointAPI            = "api-availability"
	EndpointCloudFormation = "cloudformation-availability"
)

type RegionRef struct {
	Name string `json:"name"`
}

// Item is one entry of an availability endpoint.
type Item struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Type         string      `json:"type"`
	ParentID     string      `json:"parentId"`
	MarketingURL string      `json:"marketingUrl"`
	Available    []RegionRef `json:"available"`
	NotAvailable []RegionRef `json:"notAvailable"`
	Planned      []RegionRef `json:"planned"`
	Planning     []RegionRef `json:"planning"`
}

// Region is one entry of the regions endpoint.
type Region struct {
	RegionName             string `json:"regionName"`
	LongName               string `json:"longName"`
	Partition              string `json:"partition"`
	AvailabilityStatus     string `json:"availabilityStatus"`
	CloudFormationResource bool   `json:"cloudFormationResource"`
	Feature                bool   `json:"feature"`
	Operation              bool   `json:"operation"`
}

// Snapshot is one full crawl.
type Snapshot struct {
	Regions        []Region
	Services       []Item
	API            []Item
	CloudFormation []Item
}

// Client fetches from the capabilities API.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	// Retries is the number of extra attempts for a failing request.
	Retries int
	// Backoff is the base delay between attempts, doubled each retry.
	Backoff time.Duration
}

// NewClient returns a client with production defaults.
func NewClient() *Client {
	return &Client{
		BaseURL: DefaultBaseURL,
		HTTP:    &http.Client{Timeout: 60 * time.Second},
		Retries: 3,
		Backoff: time.Second,
	}
}

type page[T any] struct {
	Items      []T    `json:"items"`
	NextToken  string `json:"nextToken"`
	TotalCount *int   `json:"totalCount"`
}

// Fetch crawls every endpoint. Any failure fails the whole crawl so callers
// never merge a partial snapshot.
func (c *Client) Fetch(ctx context.Context) (Snapshot, error) {
	var (
		s   Snapshot
		err error
	)
	if s.Regions, err = crawl[Region](ctx, c, "regions", url.Values{}); err != nil {
		return Snapshot{}, err
	}
	for _, e := range []struct {
		endpoint string
		dst      *[]Item
	}{{EndpointServices, &s.Services}, {EndpointAPI, &s.API}, {EndpointCloudFormation, &s.CloudFormation}} {
		if *e.dst, err = c.Items(ctx, e.endpoint); err != nil {
			return Snapshot{}, err
		}
	}
	return s, nil
}

// Items crawls one availability endpoint.
func (c *Client) Items(ctx context.Context, endpoint string) ([]Item, error) {
	return crawl[Item](ctx, c, endpoint, url.Values{"maxResults": {pageSize}, "sortOrder": {"asc"}})
}

// crawl follows nextToken. The token is bound to the filters of the first
// request, so params stay identical on every page and only nextToken is added.
func crawl[T any](ctx context.Context, c *Client, endpoint string, params url.Values) ([]T, error) {
	var all []T
	token := ""
	for pages := 0; ; pages++ {
		if pages >= maxPages {
			return nil, fmt.Errorf("%s: gave up after %d pages", endpoint, maxPages)
		}
		q := url.Values{}
		for k, v := range params {
			q[k] = v
		}
		if token != "" {
			q.Set("nextToken", token)
		}
		var p page[T]
		if err := c.getJSON(ctx, endpoint, q, &p); err != nil {
			return nil, err
		}
		all = append(all, p.Items...)

		done := p.NextToken == "" || len(p.Items) == 0
		if p.TotalCount != nil && len(all) >= *p.TotalCount {
			done = true
		}
		if done {
			if p.TotalCount != nil && len(all) < *p.TotalCount {
				return nil, fmt.Errorf("%s: crawl ended at %d of %d items", endpoint, len(all), *p.TotalCount)
			}
			return all, nil
		}
		token = p.NextToken
	}
}

func (c *Client) getJSON(ctx context.Context, endpoint string, q url.Values, out any) error {
	u := fmt.Sprintf("%s/%s?%s", c.BaseURL, endpoint, q.Encode())
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.Backoff << (attempt - 1)):
			}
		}
		retry, err := c.try(ctx, u, out)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retry {
			break
		}
	}
	return fmt.Errorf("%s: %w", endpoint, lastErr)
}

// try makes one request and reports whether a failure is worth retrying.
func (c *Client) try(ctx context.Context, u string, out any) (retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", "myerscode-aws-meta-generator (+https://github.com/myerscode/aws-meta)")
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return true, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return true, err
	}
	if len(body) > maxBodyBytes {
		return false, fmt.Errorf("response larger than %d bytes", maxBodyBytes)
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return true, fmt.Errorf("status %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("status %d: %.200s", resp.StatusCode, body)
	}
	return false, json.Unmarshal(body, out)
}
