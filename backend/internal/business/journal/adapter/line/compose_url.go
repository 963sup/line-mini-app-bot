package line

import (
	"net/url"

	"github.com/963sup/line-mini-app-bot/internal/transport/line/navigation"
)

func JournalURL(appURL string, repositoryIDs ...string) string {
	if appURL == "" {
		return ""
	}
	u, err := url.Parse(appURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	q := u.Query()
	q.Set("journal", "1")
	q.Set("journalCompose", "1")
	if id := navigation.LinkedRepositoryID(repositoryIDs); id != "" {
		q.Set("journalRepository", id)
	}
	u.RawQuery = q.Encode()
	return u.String()
}
