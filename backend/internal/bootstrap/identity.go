package bootstrap

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
)

func newLineAccounts(miniProvider, botProvider string, configured bool, getClient func() (*firestore.Client, error)) (*composition.Accounts, error) {
	if !configured || !validChannelID(miniProvider) || miniProvider != botProvider {
		return nil, errors.New("LINE account resolution requires Firestore and matching LINE provider IDs")
	}
	client, err := getClient()
	if err != nil {
		return nil, err
	}
	return composition.NewLINEAccounts(client, miniProvider), nil
}

func newSessions(firestoreConfigured bool, getFirestore func() (*firestore.Client, error), channel, provider string) (*composition.Sessions, error) {
	if !firestoreConfigured || channel == "" {
		return nil, nil
	}
	client, err := getFirestore()
	if err != nil {
		return nil, err
	}
	return composition.NewSessions(client, lineplatform.Issuer, provider, channel), nil
}

// Only the selected environment supplies the public configuration and audience.
func newMiniAppAuthenticator(environment string) (*composition.Authenticator, string, error) {
	return miniAppAuthenticator(environment, &http.Client{Timeout: 5 * time.Second})
}

func miniAppAuthenticator(environment string, client *http.Client) (*composition.Authenticator, string, error) {
	if environment == "" {
		environment = "developing"
	}
	switch environment {
	case "developing", "review", "published":
	default:
		return nil, "", fmt.Errorf("invalid LINE_MINI_APP_ENV: use developing, review or published")
	}
	prefix := "LINE_MINI_APP_" + strings.ToUpper(environment) + "_"
	channelID, liffID, endpoint := os.Getenv(prefix+"CHANNEL_ID"), os.Getenv(prefix+"LIFF_ID"), os.Getenv(prefix+"ENDPOINT_URL")
	if !validChannelID(channelID) {
		return nil, "", fmt.Errorf("%sCHANNEL_ID must contain only digits", prefix)
	}
	if !strings.HasPrefix(liffID, channelID+"-") || !regexp.MustCompile(`^[0-9]+-[A-Za-z0-9]+$`).MatchString(liffID) {
		return nil, "", fmt.Errorf("%sLIFF_ID must be nonempty and match the selected Channel ID", prefix)
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" {
		return nil, "", fmt.Errorf("%sENDPOINT_URL must be an absolute HTTPS URL without credentials or fragment", prefix)
	}
	return composition.NewAuthenticator(channelID, liffID, &lineplatform.Verifier{ChannelID: channelID, Client: client}), endpoint, nil
}

// miniAppURL returns the permanent LINE entry point for a configured LIFF app.
func miniAppURL(liffID string) string {
	if liffID == "" {
		return ""
	}
	return "https://miniapp.line.me/" + liffID
}

func lineMembership(accounts *composition.Accounts, token string, timeout time.Duration, transport http.RoundTripper) *composition.GroupMembership {
	if token == "" {
		return nil
	}
	return composition.NewLINEGroupMembership(accounts, &lineplatform.Membership{
		Token: token, Timeout: timeout,
		Client: &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	})
}
