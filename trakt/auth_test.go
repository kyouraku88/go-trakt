package trakt_test

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kyouraku88/go-trakt/trakt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tokenBody(access string) map[string]any {
	return map[string]any{
		"access_token": access, "token_type": "bearer", "expires_in": 7 * 24 * 3600,
		"refresh_token": "refresh-" + access, "scope": "public", "created_at": 1,
	}
}

func TestAuthService_DeviceFlow(t *testing.T) {
	t.Parallel()

	var polls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth/device/code", func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("Authorization"))

		var body map[string]string
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "test-client", body["client_id"])
		writeJSON(w, http.StatusOK, map[string]any{
			"device_code": "dev", "user_code": "ABCD1234", "verification_url": "https://trakt.tv/activate",
			"expires_in": 600, "interval": 1,
		})
	})
	mux.HandleFunc("POST /oauth/device/token", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "dev", body["code"])

		if polls.Add(1) < 2 {
			w.WriteHeader(http.StatusBadRequest) // pending
			return
		}

		writeJSON(w, http.StatusOK, tokenBody("access"))
	})

	c := newTestClient(t, mux)

	code, err := c.Auth.RequestDeviceCode(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "ABCD1234", code.UserCode)

	tok, err := c.Auth.WaitForDeviceToken(t.Context(), code)
	require.NoError(t, err)
	assert.Equal(t, "access", tok.AccessToken)
	assert.Equal(t, "refresh-access", tok.RefreshToken)
	assert.WithinDuration(t, time.Now().Add(7*24*time.Hour), tok.ExpiresAt, time.Minute)
	assert.Equal(t, int32(2), polls.Load())
}

func TestAuthService_WaitForDeviceToken_Denied(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth/device/token", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot) // 418: denied
	})

	c := newTestClient(t, mux)

	_, err := c.Auth.WaitForDeviceToken(t.Context(), &trakt.DeviceCode{DeviceCode: "dev", ExpiresIn: 60, Interval: 1})

	var apiErr *trakt.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusTeapot, apiErr.StatusCode)
}

func TestAuthService_ExchangeAndRefresh(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth/token", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "secret", body["client_secret"])

		switch body["grant_type"] {
		case "authorization_code":
			assert.Equal(t, "the-code", body["code"])
			assert.Equal(t, "verifier", body["code_verifier"])
			assert.Equal(t, "https://app/cb", body["redirect_uri"])
			writeJSON(w, http.StatusOK, tokenBody("one"))
		case "refresh_token":
			assert.Equal(t, "refresh-one", body["refresh_token"])
			writeJSON(w, http.StatusOK, tokenBody("two"))
		default:
			t.Errorf("unexpected grant_type %q", body["grant_type"])
		}
	})

	c := newTestClient(t, mux, trakt.WithClientSecret("secret"))

	tok, err := c.Auth.Exchange(t.Context(), "the-code", "https://app/cb", trakt.WithCodeVerifier("verifier"))
	require.NoError(t, err)
	assert.Equal(t, "one", tok.AccessToken)

	tok, err = c.Auth.Refresh(t.Context(), tok.RefreshToken, trakt.DefaultRedirectURI)
	require.NoError(t, err)
	assert.Equal(t, "two", tok.AccessToken)
}

func TestAuthService_RefreshError(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth/token", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "The provided token is invalid."})
	})

	c := newTestClient(t, mux)

	_, err := c.Auth.Refresh(t.Context(), "bad", trakt.DefaultRedirectURI)

	var apiErr *trakt.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, "invalid_grant: The provided token is invalid.", apiErr.Message)
}

func TestAuthService_Revoke(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth/revoke", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "tok", body["token"])
		w.WriteHeader(http.StatusOK)
	})

	c := newTestClient(t, mux)
	require.NoError(t, c.Auth.Revoke(t.Context(), "tok"))
}
