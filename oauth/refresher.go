package oauth

import (
	"context"
	"fmt"
	"sync"
)

// Refresher renews an access token and keeps track of the refresh token.
//
// The auth server issues a new pair on every renewal, so the previous refresh
// token stops working. Refresher stores the new one and reports the whole pair
// through the onRenewed callback, which is where an application saves it.
//
// Pass Refresh to b24gosdk.WithTokenRefresher to renew tokens automatically.
type Refresher struct {
	client    *Client
	onRenewed func(TokenResponse)

	mu           sync.Mutex
	refreshToken string
}

// NewRefresher creates a Refresher starting from a stored refresh token.
//
// onRenewed is called after every successful renewal, outside of any lock, and
// may be nil. Persist the received pair: after a restart the application must
// continue from the latest refresh token.
func NewRefresher(client *Client, refreshToken string, onRenewed func(TokenResponse)) *Refresher {
	return &Refresher{
		client:       client,
		onRenewed:    onRenewed,
		refreshToken: refreshToken,
	}
}

// Refresh obtains a new access token, storing the rotated refresh token.
func (r *Refresher) Refresh(ctx context.Context) (string, error) {
	if r == nil || r.client == nil {
		return "", fmt.Errorf("b24 oauth: refresher has no client")
	}

	resp, err := r.renew(ctx)
	if err != nil {
		return "", err
	}
	if r.onRenewed != nil {
		r.onRenewed(*resp)
	}
	return resp.AccessToken, nil
}

// RefreshToken returns the refresh token currently stored.
func (r *Refresher) RefreshToken() string {
	if r == nil {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.refreshToken
}

func (r *Refresher) renew(ctx context.Context) (*TokenResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.refreshToken == "" {
		return nil, fmt.Errorf("b24 oauth: no refresh token stored")
	}

	resp, err := r.client.RefreshToken(ctx, r.refreshToken)
	if err != nil {
		return nil, err
	}
	if resp.RefreshToken != "" {
		r.refreshToken = resp.RefreshToken
	}
	return resp, nil
}
