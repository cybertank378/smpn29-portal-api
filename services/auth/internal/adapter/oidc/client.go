package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/domain"
)

const (
	defaultHTTPTimeout = 10 * time.Second
	maxResponseBytes   = 1 << 20
)

// Config menyimpan parameter IdP OIDC.
type Config struct {
	IssuerURL    string
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

// Client mengimplementasikan domain.OIDCProvider.
type Client struct {
	cfg        Config
	httpClient *http.Client
}

// New membuat instance klien OIDC baru.
func New(cfg Config) *Client {
	return &Client{
		cfg: Config{
			IssuerURL:    strings.TrimRight(cfg.IssuerURL, "/"),
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
		},
		httpClient: &http.Client{Timeout: defaultHTTPTimeout},
	}
}

// AuthorizationURL menyusun URL redirect login ke IdP OIDC.
func (c *Client) AuthorizationURL(state string) (string, error) {
	if c.cfg.IssuerURL == "" || c.cfg.ClientID == "" || c.cfg.RedirectURL == "" {
		return "", errors.New("konfigurasi OIDC belum lengkap")
	}
	endpoint, err := url.Parse(c.cfg.IssuerURL + "/authorize")
	if err != nil {
		return "", fmt.Errorf("URL issuer OIDC tidak valid: %w", err)
	}
	q := endpoint.Query()
	q.Set("response_type", "code")
	q.Set("client_id", c.cfg.ClientID)
	q.Set("redirect_uri", c.cfg.RedirectURL)
	q.Set("scope", "openid profile email")
	q.Set("state", state)
	endpoint.RawQuery = q.Encode()
	return endpoint.String(), nil
}

// ExchangeAndFetchProfile menukar authorization code menjadi profil userinfo.
func (c *Client) ExchangeAndFetchProfile(ctx context.Context, code string) (domain.OIDCProfile, error) {
	if code == "" {
		return domain.OIDCProfile{}, errors.New("authorization code tidak boleh kosong")
	}

	token, err := c.exchangeToken(ctx, code)
	if err != nil {
		return domain.OIDCProfile{}, err
	}
	return c.fetchUserInfo(ctx, token)
}

func (c *Client) exchangeToken(ctx context.Context, code string) (string, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", c.cfg.RedirectURL)
	form.Set("client_id", c.cfg.ClientID)
	if c.cfg.ClientSecret != "" {
		form.Set("client_secret", c.cfg.ClientSecret)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.IssuerURL+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("gagal membuat permintaan token OIDC: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("gagal menghubungi token endpoint OIDC: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return "", fmt.Errorf("gagal membaca respons token OIDC: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token endpoint OIDC mengembalikan status %d", resp.StatusCode)
	}

	var parsed struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("gagal mengurai respons token OIDC: %w", err)
	}
	if parsed.AccessToken == "" {
		return "", errors.New("access_token dari IdP OIDC kosong")
	}
	return parsed.AccessToken, nil
}

func (c *Client) fetchUserInfo(ctx context.Context, accessToken string) (domain.OIDCProfile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.IssuerURL+"/userinfo", nil)
	if err != nil {
		return domain.OIDCProfile{}, fmt.Errorf("gagal membuat permintaan userinfo OIDC: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return domain.OIDCProfile{}, fmt.Errorf("gagal menghubungi userinfo endpoint OIDC: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return domain.OIDCProfile{}, fmt.Errorf("gagal membaca respons userinfo OIDC: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return domain.OIDCProfile{}, fmt.Errorf("userinfo endpoint OIDC mengembalikan status %d", resp.StatusCode)
	}

	var info struct {
		Sub               string `json:"sub"`
		PreferredUsername string `json:"preferred_username"`
		Email             string `json:"email"`
		Name              string `json:"name"`
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return domain.OIDCProfile{}, fmt.Errorf("gagal mengurai respons userinfo OIDC: %w", err)
	}
	if info.Sub == "" {
		return domain.OIDCProfile{}, errors.New("klaim sub dari IdP OIDC tidak ditemukan")
	}

	username := info.PreferredUsername
	if username == "" {
		username = info.Email
	}
	fullName := info.Name
	if fullName == "" {
		fullName = username
	}
	return domain.OIDCProfile{
		Sub:      info.Sub,
		Username: username,
		Email:    info.Email,
		FullName: fullName,
	}, nil
}
