package trakt

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-resty/resty/v2"
)

// DefaultRedirectURI is the redirect URI for out-of-band (copy/paste) OAuth flows.
const DefaultRedirectURI = "urn:ietf:wg:oauth:2.0:oob"

const fieldClientID = "client_id"

// AuthService provides methods for the /oauth endpoints.
type AuthService service

// Token is an OAuth token pair.
type Token struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	Scope        string    `json:"scope,omitempty"`
}

// tokenResponse is the raw body of a successful token exchange.
type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	CreatedAt    int64  `json:"created_at"`
}

func (r tokenResponse) token() Token {
	return Token{
		AccessToken:  r.AccessToken,
		RefreshToken: r.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Duration(r.ExpiresIn) * time.Second),
		Scope:        r.Scope,
	}
}

// DeviceCode is the response of a device code request. Show UserCode and VerificationURL to the
// user, then poll with WaitForDeviceToken.
type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// ---------------------------------------------------------------------------
// Device flow
// ---------------------------------------------------------------------------

// RequestDeviceCode starts the device authentication flow.
func (s *AuthService) RequestDeviceCode(ctx context.Context) (*DeviceCode, error) {
	resp, err := s.client.R().
		SetContext(ctx).
		SetResult(&DeviceCode{}).
		SetBody(map[string]string{fieldClientID: s.clientID}).
		Post(s.authURL + "/oauth/device/code")
	if err != nil {
		return nil, fmt.Errorf("trakt: request device code: %w", err)
	}

	if err := checkResponse(resp); err != nil {
		return nil, fmt.Errorf("trakt: request device code: %w", err)
	}

	return ptrResult[DeviceCode](resp)
}

// PollDeviceToken polls once for the access token of a device code. A user that has not yet
// authorized the app yields an *APIError with status 400; see WaitForDeviceToken for a polling loop.
func (s *AuthService) PollDeviceToken(ctx context.Context, deviceCode string) (*Token, error) {
	body := map[string]string{"code": deviceCode, fieldClientID: s.clientID}
	if s.clientSecret != "" {
		body["client_secret"] = s.clientSecret
	}

	resp, err := s.client.R().
		SetContext(ctx).
		SetResult(&tokenResponse{}).
		SetBody(body).
		Post(s.authURL + "/oauth/device/token")
	if err != nil {
		return nil, fmt.Errorf("trakt: poll device token: %w", err)
	}

	if err := checkResponse(resp); err != nil {
		return nil, fmt.Errorf("trakt: poll device token: %w", err)
	}

	return tokenFrom(resp)
}

// WaitForDeviceToken polls at the interval Trakt asked for until the user authorizes the app, the
// code expires, the user denies it, or ctx is done.
func (s *AuthService) WaitForDeviceToken(ctx context.Context, code *DeviceCode) (*Token, error) {
	interval := time.Duration(code.Interval) * time.Second
	deadline := time.Now().Add(time.Duration(code.ExpiresIn) * time.Second)

	for {
		timer := time.NewTimer(interval)

		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, fmt.Errorf("trakt: wait for device token: %w", ctx.Err())
		case <-timer.C:
		}

		tok, err := s.PollDeviceToken(ctx, code.DeviceCode)
		if err == nil {
			return tok, nil
		}

		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			return nil, err
		}

		switch apiErr.StatusCode {
		case http.StatusBadRequest: // pending: keep polling
		case http.StatusTooManyRequests: // slow down
			interval += time.Second
		default: // not found, already used, expired, denied
			return nil, err
		}

		if time.Now().After(deadline) {
			return nil, fmt.Errorf("trakt: wait for device token: device code expired after %d seconds", code.ExpiresIn)
		}
	}
}

// ---------------------------------------------------------------------------
// Authorization code flow, refresh, revoke
// ---------------------------------------------------------------------------

// ExchangeOption is a functional option for AuthService.Exchange.
type ExchangeOption func(map[string]string)

// WithCodeVerifier sends the PKCE code verifier whose hash was sent as the code_challenge.
func WithCodeVerifier(v string) ExchangeOption {
	return func(b map[string]string) {
		b["code_verifier"] = v
	}
}

// Exchange trades an authorization code for a token.
func (s *AuthService) Exchange(ctx context.Context, code, redirectURI string, opts ...ExchangeOption) (*Token, error) {
	body := map[string]string{
		"code":         code,
		fieldClientID:  s.clientID,
		"redirect_uri": redirectURI,
		"grant_type":   "authorization_code",
	}
	if s.clientSecret != "" {
		body["client_secret"] = s.clientSecret
	}

	for _, o := range opts {
		o(body)
	}

	return s.token(ctx, "exchange code", body)
}

// Refresh trades a refresh token for a new token pair. Refresh tokens are single use: persist the
// returned RefreshToken before the next refresh.
func (s *AuthService) Refresh(ctx context.Context, refreshToken, redirectURI string) (*Token, error) {
	body := map[string]string{
		"refresh_token": refreshToken,
		fieldClientID:   s.clientID,
		"redirect_uri":  redirectURI,
		"grant_type":    "refresh_token",
	}
	if s.clientSecret != "" {
		body["client_secret"] = s.clientSecret
	}

	return s.token(ctx, "refresh token", body)
}

func (s *AuthService) token(ctx context.Context, op string, body map[string]string) (*Token, error) {
	resp, err := s.client.R().
		SetContext(ctx).
		SetResult(&tokenResponse{}).
		SetBody(body).
		Post(s.authURL + "/oauth/token")
	if err != nil {
		return nil, fmt.Errorf("trakt: %s: %w", op, err)
	}

	if err := checkResponse(resp); err != nil {
		return nil, fmt.Errorf("trakt: %s: %w", op, err)
	}

	return tokenFrom(resp)
}

// Revoke invalidates an access token, e.g. when a user signs out.
func (s *AuthService) Revoke(ctx context.Context, accessToken string) error {
	body := map[string]string{"token": accessToken, fieldClientID: s.clientID}
	if s.clientSecret != "" {
		body["client_secret"] = s.clientSecret
	}

	resp, err := s.client.R().
		SetContext(ctx).
		SetBody(body).
		Post(s.authURL + "/oauth/revoke")
	if err != nil {
		return fmt.Errorf("trakt: revoke token: %w", err)
	}

	if err := checkResponse(resp); err != nil {
		return fmt.Errorf("trakt: revoke token: %w", err)
	}

	return nil
}

func tokenFrom(resp *resty.Response) (*Token, error) {
	raw, err := ptrResult[tokenResponse](resp)
	if err != nil {
		return nil, err
	}

	tok := raw.token()

	return &tok, nil
}
