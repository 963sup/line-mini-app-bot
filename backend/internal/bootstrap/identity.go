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

	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"

	"cloud.google.com/go/firestore"
	accountsdb "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/firestore"
	identityhttp "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/http"
	identityline "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/line"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/application/session"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
)

func newLineAccounts(miniProvider, botProvider string, configured bool, getClient func() (*firestore.Client, error)) (*identityline.Accounts, error) {
	if !configured || !validChannelID(miniProvider) || miniProvider != botProvider {
		return nil, errors.New("LINE account resolution requires Firestore and matching LINE provider IDs")
	}
	client, err := getClient()
	if err != nil {
		return nil, err
	}
	return &identityline.Accounts{Store: accountsdb.Accounts{Client: client}, Provider: miniProvider}, nil
}

func newSessions(firestoreConfigured bool, getFirestore func() (*firestore.Client, error), channel, provider string) (*session.Service, error) {
	if !firestoreConfigured || channel == "" {
		return nil, nil
	}
	client, err := getFirestore()
	if err != nil {
		return nil, err
	}
	store := &accountsdb.SessionStore{Client: client, Issuer: lineplatform.Issuer, Provider: provider}
	return session.New(store, channel), nil
}

// Only the selected environment supplies the public configuration and audience.
func newMiniAppAuthenticator(environment string) (*identityhttp.Authenticator, string, error) {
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
	return &identityhttp.Authenticator{
		ChannelID: channelID,
		LIFFID:    liffID,
		Verifier: &lineplatform.Verifier{
			ChannelID: channelID,
			Client:    &http.Client{Timeout: 5 * time.Second},
		},
	}, endpoint, nil
}

// miniAppURL returns the permanent LINE entry point for a configured LIFF app.
func miniAppURL(liffID string) string {
	if liffID == "" {
		return ""
	}
	return "https://miniapp.line.me/" + liffID
}

func lineMembership(accounts *identityline.Accounts, token string, timeout time.Duration) *identityline.GroupMembership {
	if token == "" {
		return nil
	}
	return &identityline.GroupMembership{Accounts: accounts, Remote: &lineplatform.Membership{
		Token: token, Timeout: timeout,
		Client: &http.Client{Transport: httptransport.TraceTransport{}, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}}
}
