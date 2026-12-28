// Purpose: Build issuer-bound OAuth handlers from user-managed credential profiles.
// Pattern: Official SDK authorization adapter.
// Usage: HTTP connections select a bearer token or a vault-backed OAuth profile.
// Related: internal/mcp/interaction.go, internal/mcp/client.go.
package mcp

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/auth/extauth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"
)

type profile struct {
	Auth, ClientID, Secret, Issuer, Redirect, MetadataURL string
	IdPIssuer, IdPClientID, IdPSecret                     string
	Scopes                                                []string
}

func credentialsFor(id, secret, issuer string) *oauthex.ClientCredentials {
	c := &oauthex.ClientCredentials{ClientID: id, Issuer: issuer}
	if secret != "" {
		c.ClientSecretAuth = &oauthex.ClientSecretAuth{ClientSecret: secret}
	}
	return c
}

func (r *Runtime) authorization(e entry, c *connection, secret string) (auth.OAuthHandler, error) {
	var p profile
	if json.Unmarshal([]byte(secret), &p) != nil {
		return nil, invalid("OAuth settings")
	}
	for _, s := range []string{p.Secret, p.IdPSecret} {
		if s != "" {
			if err := r.vault.Remember(s); err != nil {
				return nil, err
			}
		}
	}
	if p.ClientID != "" && !strings.HasPrefix(p.Issuer, "https://") {
		return nil, invalid("issuer")
	}
	creds := credentialsFor(p.ClientID, p.Secret, p.Issuer)
	if p.Auth == "client_credentials" {
		return extauth.NewClientCredentialsHandler(&extauth.ClientCredentialsHandlerConfig{Credentials: creds})
	}
	if p.Redirect == "" {
		p.Redirect = "http://127.0.0.1:49152/callback"
	}
	if !strings.HasPrefix(p.Redirect, "http://127.0.0.1:") || strings.ContainsAny(p.Redirect, "@?#") {
		return nil, invalid("loopback redirect")
	}
	fetch := r.codeFetcher(e, c, p.Redirect)
	switch p.Auth {
	case "oauth":
		config := &auth.AuthorizationCodeHandlerConfig{RedirectURL: p.Redirect, AuthorizationCodeFetcher: fetch}
		if p.MetadataURL != "" {
			config.ClientIDMetadataDocumentConfig = &auth.ClientIDMetadataDocumentConfig{URL: p.MetadataURL}
		}
		if p.ClientID != "" {
			config.PreregisteredClient = creds
		}
		if p.MetadataURL == "" && p.ClientID == "" {
			config.DynamicClientRegistrationConfig = &auth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{ClientName: "MECA", RedirectURIs: []string{p.Redirect}, TokenEndpointAuthMethod: "none"}}
		}
		return auth.NewAuthorizationCodeHandler(config)
	case "enterprise":
		if !strings.HasPrefix(p.IdPIssuer, "https://") {
			return nil, invalid("IdP issuer")
		}
		idp := credentialsFor(p.IdPClientID, p.IdPSecret, p.IdPIssuer)
		return extauth.NewEnterpriseHandler(&extauth.EnterpriseHandlerConfig{IdPIssuerURL: p.IdPIssuer, IdPCredentials: idp, MCPAuthServerURL: p.Issuer, MCPResourceURI: e.Target, MCPCredentials: creds, MCPScopes: p.Scopes, IDTokenFetcher: func(ctx context.Context) (*oauth2.Token, error) {
			return extauth.PerformOIDCLogin(ctx, &extauth.OIDCLoginConfig{IssuerURL: p.IdPIssuer, Credentials: idp, RedirectURL: p.Redirect}, fetch)
		}})
	}
	return nil, invalid("OAuth flow")
}
