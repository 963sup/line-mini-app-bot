package bootstrap

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
)

func TestFirestoreConnectionCheckReadsOnlySelectedDocument(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	const project = "demo-firestore-read-check"
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	selected := client.Collection("diagnostic").NewDoc()
	other := client.Collection("diagnostic").NewDoc()
	for _, ref := range []*firestore.DocumentRef{selected, other} {
		if _, err := ref.Create(ctx, map[string]any{"private": "contents deliberately omitted"}); err != nil {
			t.Fatal(err)
		}
	}
	before, err := client.GetAll(ctx, []*firestore.DocumentRef{selected, other})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FIRESTORE_DATABASE_ID", "")
	t.Setenv("GOOGLE_CLOUD_PROJECT", "")
	if err := CheckFirestore(ctx, []string{"-document", "diagnostic/" + selected.ID}); err == nil {
		t.Fatal("missing project accepted")
	}
	t.Setenv("GOOGLE_CLOUD_PROJECT", project)
	if err := CheckFirestore(ctx, []string{"-document", "diagnostic/../private/row"}); err == nil {
		t.Fatal("invalid document path accepted")
	}
	missing := client.Collection("diagnostic").NewDoc()
	if err := CheckFirestore(ctx, []string{"-document", "diagnostic/" + missing.ID}); err == nil || !strings.Contains(err.Error(), "NotFound") {
		t.Fatalf("missing document must not confirm read access: %v", err)
	}
	if err := CheckFirestore(ctx, []string{"-document", "diagnostic/" + selected.ID}); err != nil {
		t.Fatal(err)
	}
	after, err := client.GetAll(ctx, []*firestore.DocumentRef{selected, other, missing})
	if err != nil || after[2].Exists() || !before[0].UpdateTime.Equal(after[0].UpdateTime) || !before[1].UpdateTime.Equal(after[1].UpdateTime) {
		t.Fatalf("connection check wrote a document: %v", err)
	}
}

func TestLINENavigationRequiresTheConfiguredChannel(t *testing.T) {
	t.Setenv("LINE_MINI_APP_ENV", "developing")
	t.Setenv("LINE_MINI_APP_DEVELOPING_CHANNEL_ID", "11")
	t.Setenv("LINE_MINI_APP_DEVELOPING_LIFF_ID", "11-test")
	t.Setenv("LINE_MINI_APP_DEVELOPING_ENDPOINT_URL", "https://miniapp.example")
	t.Setenv("LINE_MESSAGING_API_CHANNEL_ID", "123")
	t.Setenv("LINE_MESSAGING_API_CHANNEL_ACCESS_TOKEN", "test-token")
	t.Setenv("LINE_RICH_MENU_IMAGES_DIR", filepath.Join("..", "..", "assets", "line_rich_menu"))
	t.Setenv("LINE_RICH_MENU_RESET_ALLOWED", "false")
	before := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = before })
	verified := "456"
	requests, writes := 0, 0
	definitions := map[string]map[string]any{}
	images := map[string][]byte{}
	aliases := map[string]string{}
	defaultID := ""
	response := func(status int, data any) *http.Response {
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(raw))}
	}
	http.DefaultTransport = miniAppRoundTrip(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.URL.Host != "api.line.me" && r.URL.Host != "api-data.line.me" {
			return nil, fmt.Errorf("unexpected host %s", r.URL.Host)
		}
		if r.URL.Path == "/v2/oauth/verify" && r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil || r.Form.Get("access_token") != "test-token" {
				return nil, fmt.Errorf("token verification did not use the configured test credential")
			}
			return response(http.StatusOK, map[string]string{"client_id": verified}), nil
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			return nil, fmt.Errorf("navigation request lacks the verified credential")
		}
		path := strings.TrimPrefix(r.URL.Path, "/v2/bot/")
		if r.Method == http.MethodPost {
			writes++
		}
		switch {
		case path == "richmenu/list" && r.Method == http.MethodGet:
			return response(http.StatusOK, map[string]any{"richmenus": []string{}}), nil
		case path == "richmenu/alias/list" && r.Method == http.MethodGet:
			return response(http.StatusOK, map[string]any{"aliases": []string{}}), nil
		case path == "richmenu" && r.Method == http.MethodPost:
			id := fmt.Sprintf("menu-%d", len(definitions)+1)
			var menu map[string]any
			if err := json.NewDecoder(r.Body).Decode(&menu); err != nil {
				return nil, err
			}
			menu["richMenuId"] = id
			definitions[id] = menu
			return response(http.StatusOK, map[string]string{"richMenuId": id}), nil
		case strings.HasSuffix(path, "/content"):
			id := strings.TrimSuffix(strings.TrimPrefix(path, "richmenu/"), "/content")
			if r.Method == http.MethodGet {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(images[id]))}, nil
			}
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			images[id] = raw
			return response(http.StatusOK, struct{}{}), nil
		case path == "richmenu/alias" && r.Method == http.MethodPost:
			var alias struct{ RichMenuAliasID, RichMenuID string }
			if err := json.NewDecoder(r.Body).Decode(&alias); err != nil {
				return nil, err
			}
			if len(images[alias.RichMenuID]) == 0 {
				return nil, fmt.Errorf("published an alias before staging its image")
			}
			aliases[alias.RichMenuAliasID] = alias.RichMenuID
			return response(http.StatusOK, struct{}{}), nil
		case strings.HasPrefix(path, "richmenu/alias/") && r.Method == http.MethodGet:
			alias := strings.TrimPrefix(path, "richmenu/alias/")
			return response(http.StatusOK, map[string]string{"richMenuAliasId": alias, "richMenuId": aliases[alias]}), nil
		case strings.HasPrefix(path, "richmenu/") && r.Method == http.MethodGet:
			return response(http.StatusOK, definitions[strings.TrimPrefix(path, "richmenu/")]), nil
		case path == "user/all/richmenu" && r.Method == http.MethodGet:
			if defaultID == "" {
				return response(http.StatusNotFound, struct{}{}), nil
			}
			return response(http.StatusOK, map[string]string{"richMenuId": defaultID}), nil
		case strings.HasPrefix(path, "user/all/richmenu/") && r.Method == http.MethodPost:
			defaultID = strings.TrimPrefix(path, "user/all/richmenu/")
			return response(http.StatusOK, struct{}{}), nil
		default:
			return nil, fmt.Errorf("unexpected operation %s %s", r.Method, path)
		}
	})
	if err := SyncLINENavigation(t.Context()); err == nil || !strings.Contains(err.Error(), "different channel") || requests != 1 || writes != 0 {
		t.Fatalf("wrong-channel credential reached publication: %d, %v", writes, err)
	}
	verified = "123"
	if err := SyncLINENavigation(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(definitions) != 4 || len(images) != 4 || len(aliases) != 4 || defaultID == "" {
		t.Fatalf("configured channel did not publish and verify complete navigation: %d/%d/%d", len(definitions), len(images), len(aliases))
	}
}
