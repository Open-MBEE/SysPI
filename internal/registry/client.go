// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Endpoint struct {
	Name           string `json:"name,omitempty"`
	DefaultPublish bool   `json:"defaultPublish,omitempty"`
	URL            string `json:"url"`
	TokenEnv       string `json:"tokenEnv"`
	Certificate    string `json:"certificate"`
	Key            string `json:"key"`
	CA             string `json:"ca"`
}

type Client struct {
	endpoints []Endpoint
	clients   map[string]*http.Client
}

type Candidate struct {
	Release
	Registry string
}

func LoadClient() (*Client, error) {
	name := os.Getenv("SYSPI_REGISTRY_CONFIG")
	if name == "" {
		return nil, fmt.Errorf("set SYSPI_REGISTRY_CONFIG to a registry configuration JSON file")
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var cfg struct {
		Registries []Endpoint `json:"registries"`
	}
	dec := json.NewDecoder(io.LimitReader(f, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return nil, err
	}
	c := &Client{clients: make(map[string]*http.Client)}
	for _, ep := range cfg.Registries {
		u, err := url.Parse(ep.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("registry must be an HTTPS base URL without credentials, query or fragment")
		}
		ep.URL = strings.TrimRight(u.String(), "/")
		if c.clients[ep.URL] != nil {
			return nil, fmt.Errorf("duplicate registry %s", ep.URL)
		}
		tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
		if ep.Certificate != "" || ep.Key != "" {
			pair, err := tls.LoadX509KeyPair(ep.Certificate, ep.Key)
			if err != nil {
				return nil, err
			}
			tlsConfig.Certificates = []tls.Certificate{pair}
		}
		if ep.CA != "" {
			data, err := os.ReadFile(ep.CA)
			if err != nil {
				return nil, err
			}
			tlsConfig.RootCAs = x509.NewCertPool()
			if !tlsConfig.RootCAs.AppendCertsFromPEM(data) {
				return nil, fmt.Errorf("invalid CA PEM for %s", ep.URL)
			}
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.TLSClientConfig = tlsConfig
		c.clients[ep.URL] = &http.Client{Transport: transport, Timeout: 5 * time.Minute,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		c.endpoints = append(c.endpoints, ep)
	}
	return c, nil
}

func (c *Client) get(ctx context.Context, base, route string, query url.Values) (io.ReadCloser, error) {
	client := c.clients[base]
	if client == nil {
		return nil, fmt.Errorf("locked registry %s is not configured", base)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/"+route+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	for _, ep := range c.endpoints {
		if ep.URL == base && ep.TokenEnv != "" {
			token := os.Getenv(ep.TokenEnv)
			if token == "" {
				return nil, fmt.Errorf("registry credential environment variable %s is missing", ep.TokenEnv)
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("registry %s: HTTP %d", base, resp.StatusCode)
	}
	return resp.Body, nil
}

// Versions uses the first registry that exposes this package to the user.
func (c *Client) Versions(ctx context.Context, id string) ([]Candidate, error) {
	for _, ep := range c.endpoints {
		body, err := c.get(ctx, ep.URL, "versions", url.Values{"package": {id}})
		if err != nil {
			return nil, err
		}
		var releases []Release
		err = json.NewDecoder(io.LimitReader(body, 4<<20)).Decode(&releases)
		body.Close()
		if err != nil {
			return nil, fmt.Errorf("registry %s: invalid catalog: %w", ep.URL, err)
		}
		if len(releases) == 0 {
			continue
		}
		candidates := make([]Candidate, 0, len(releases))
		seen := make(map[string]bool)
		for _, r := range releases {
			if _, err := parseHash(r.SHA256); err != nil || seen[r.Version] {
				return nil, fmt.Errorf("registry %s: invalid or duplicate release %q", ep.URL, r.Version)
			}
			seen[r.Version] = true
			candidates = append(candidates, Candidate{r, ep.URL})
		}
		return candidates, nil
	}
	return nil, nil
}

func (c *Client) Archive(ctx context.Context, base, id, version string) (io.ReadCloser, error) {
	return c.get(ctx, base, "archive", url.Values{"package": {id}, "version": {version}})
}
