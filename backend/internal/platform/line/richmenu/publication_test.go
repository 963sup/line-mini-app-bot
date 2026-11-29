package richmenu

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

type publication struct {
	defs                  map[string]json.RawMessage
	data                  map[string]string
	menus                 map[string]string
	images                map[string]bool
	aliases               map[string]string
	defaultID             string
	writes, creates       int
	failUpload, failAlias bool
	requireNewDefault     bool
	defaultStatus         int
}

func (p *publication) RoundTrip(r *http.Request) (*http.Response, error) {
	path := strings.TrimPrefix(r.URL.Path, "/v2/bot/")
	code, body := 200, `{}`
	header := make(http.Header)
	if r.Method != "GET" {
		p.writes++
	}
	switch {
	case path == "richmenu/list":
		var menus []map[string]string
		for id, name := range p.menus {
			menus = append(menus, map[string]string{"richMenuId": id, "name": name})
		}
		data, _ := json.Marshal(map[string]any{"richmenus": menus})
		body = string(data)
	case path == "richmenu/alias/list":
		var aliases []map[string]string
		for alias, id := range p.aliases {
			aliases = append(aliases, map[string]string{"richMenuAliasId": alias, "richMenuId": id})
		}
		data, _ := json.Marshal(map[string]any{"aliases": aliases})
		body = string(data)
	case r.Method == "DELETE" && strings.HasPrefix(path, "richmenu/") && !strings.HasPrefix(path, "richmenu/alias/"):
		id := strings.TrimPrefix(path, "richmenu/")
		if p.requireNewDefault && p.defaultID == "old" {
			return nil, fmt.Errorf("deleted old menu before default switched")
		}
		delete(p.menus, id)
		delete(p.images, id)
	case path == "richmenu" && r.Method == "POST":

		var menu struct {
			Name string `json:"name"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &menu)
		p.creates++
		id := fmt.Sprint(p.creates)
		p.defs[id] = raw
		p.menus[id] = menu.Name
		body = `{"richMenuId":"` + id + `"}`
	case strings.HasSuffix(path, "/content"):
		id := strings.Split(path, "/")[1]
		if r.Method == "POST" {
			if p.failUpload {
				code = 500
			} else {
				raw, _ := io.ReadAll(r.Body)
				p.data[id] = string(raw)
				p.images[id] = true
			}
		} else if !p.images[id] {
			code = 404
		} else {
			body = p.data[id]
		}
	case r.Method == "GET" && strings.HasPrefix(path, "richmenu/") && !strings.Contains(path, "alias"):
		id := strings.TrimPrefix(path, "richmenu/")
		var m map[string]any
		_ = json.Unmarshal(p.defs[id], &m)
		m["richMenuId"] = id
		raw, _ := json.Marshal(m)
		body = string(raw)
	case path == "richmenu/alias" || strings.HasPrefix(path, "richmenu/alias/"):
		alias := strings.TrimPrefix(path, "richmenu/alias/")
		if r.Method == "DELETE" {
			delete(p.aliases, alias)
			break
		}
		if r.Method == "GET" {
			body = `{"richMenuAliasId":"` + alias + `","richMenuId":"` + p.aliases[alias] + `"}`
			break
		}
		var value struct {
			Alias string `json:"richMenuAliasId"`
			ID    string `json:"richMenuId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&value)
		if path == "richmenu/alias" {
			alias = value.Alias
		}
		if p.failAlias && alias == "rich-menu-tab-two" {
			code = 500
			break
		}
		p.aliases[alias] = value.ID
	case path == "user/all/richmenu":
		if r.Method == "DELETE" {
			p.defaultID = ""
			break
		}
		if p.defaultStatus != 0 {
			code = p.defaultStatus
		} else if p.defaultID == "" {
			code = 404
		} else {
			body = `{"richMenuId":"` + p.defaultID + `"}`
		}
	case strings.HasPrefix(path, "user/all/richmenu/"):
		p.defaultID = strings.TrimPrefix(path, "user/all/richmenu/")
	default:
		return nil, fmt.Errorf("unexpected operation %s %s", r.Method, path)
	}
	if code >= 400 {
		body = `{"message":"failure"}`
	}
	return &http.Response{StatusCode: code, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func publicationFixture(t *testing.T) (*publication, *messaging_api.MessagingApiAPI, *messaging_api.MessagingApiBlobAPI, []Menu) {
	t.Helper()
	p := &publication{defs: map[string]json.RawMessage{}, data: map[string]string{}, menus: map[string]string{}, images: map[string]bool{}, aliases: map[string]string{}}
	client := &http.Client{Transport: p}
	api, err := messaging_api.NewMessagingApiAPI("test", messaging_api.WithHTTPClient(client))
	if err != nil {
		t.Fatal(err)
	}
	blob, err := messaging_api.NewMessagingApiBlobAPI("test", messaging_api.WithBlobHTTPClient(client))
	if err != nil {
		t.Fatal(err)
	}
	var imageData bytes.Buffer
	if err := jpeg.Encode(&imageData, image.NewGray(image.Rect(0, 0, 2500, 1686)), nil); err != nil {
		t.Fatal(err)
	}
	menus := []Menu{{Alias: "rich-menu-tab-one", Request: &messaging_api.RichMenuRequest{Name: "One", Size: &messaging_api.RichMenuSize{Width: 2500, Height: 1686}}, Image: imageData.Bytes()}, {Alias: "rich-menu-tab-two", Request: &messaging_api.RichMenuRequest{Name: "Two", Size: &messaging_api.RichMenuSize{Width: 2500, Height: 1686}}, Image: imageData.Bytes()}}
	return p, api, blob, menus
}

func TestSyncStagesAllImagesAndConvergesWithoutFurtherWrites(t *testing.T) {
	p, api, blob, menus := publicationFixture(t)
	p.failUpload = true
	if err := Sync(context.Background(), api, blob, menus, true); err == nil {
		t.Fatal("upload failure accepted")
	}
	if len(p.aliases) != 0 || p.defaultID != "" {
		t.Fatal("failed staging changed live navigation")
	}
	p.failUpload = false
	if err := Sync(context.Background(), api, blob, menus, true); err != nil {
		t.Fatal(err)
	}
	writes := p.writes
	if p.defaultID != p.aliases["rich-menu-tab-one"] || !p.images[p.aliases["rich-menu-tab-two"]] {
		t.Fatal("publication incomplete")
	}
	if err := Sync(context.Background(), api, blob, menus, true); err != nil {
		t.Fatal(err)
	}
	if p.writes != writes || p.creates != 2 {
		t.Fatal("unchanged publication wrote to LINE")
	}
	if menus[0].Request.Name != "One" {
		t.Fatal("Sync mutated navigation configuration")
	}
}

func TestSyncAliasFailureCanConvergeAndDefaultLookupFailureStops(t *testing.T) {
	p, api, blob, menus := publicationFixture(t)
	p.failAlias = true
	if err := Sync(context.Background(), api, blob, menus, true); err == nil || p.defaultID != "" || len(p.aliases) != 1 {
		t.Fatal("partial alias failure did not preserve the old default")
	}
	p.failAlias = false
	if err := Sync(context.Background(), api, blob, menus, true); err != nil {
		t.Fatal(err)
	}
	if p.creates != 2 {
		t.Fatal("retry duplicated already staged menus")
	}
	p.defaultStatus = 500
	writes := p.writes
	if err := Sync(context.Background(), api, blob, menus, true); err == nil {
		t.Fatal("default lookup failure ignored")
	}
	if p.writes != writes {
		t.Fatal("lookup failure caused a default write")
	}
}

func TestSyncRejectsRequestSizeMismatchBeforePublishing(t *testing.T) {
	p, api, blob, menus := publicationFixture(t)
	menus[1].Request.Size.Height = 843
	if err := Sync(context.Background(), api, blob, menus, true); err == nil {
		t.Fatal("accepted a request whose size differs from its image")
	}
	if p.writes != 0 {
		t.Fatal("size mismatch caused a LINE write")
	}
}

func TestSyncRemovesOldManagedMenusAfterPublishing(t *testing.T) {
	p, api, blob, menus := publicationFixture(t)
	p.menus["old"] = "managed-rich-menu-tab-one-" + strings.Repeat("a", 64)
	p.requireNewDefault = true
	p.menus["foreign"] = "other-tool"
	p.menus["foreignManaged"] = "managed-other-" + strings.Repeat("b", 64)
	p.images["old"] = true
	p.aliases["attendance-in"] = "old"
	p.defaultID = "old"
	if err := Sync(context.Background(), api, blob, menus, true); err != nil {
		t.Fatal(err)
	}
	if p.menus["old"] != "" || p.menus["foreign"] == "" || p.menus["foreignManaged"] == "" || p.aliases["attendance-in"] != "" || p.defaultID != p.aliases["rich-menu-tab-one"] {
		t.Fatalf("old menu reset or new publication incomplete: %+v", p)
	}
	writes := p.writes
	if err := Sync(context.Background(), api, blob, menus, true); err != nil || p.writes != writes {
		t.Fatalf("unchanged publication wrote again: %v", err)
	}
}

func TestSyncPreservesSupersededMenu(t *testing.T) {
	p, api, blob, menus := publicationFixture(t)
	p.menus["old"] = "managed-rich-menu-tab-one-" + strings.Repeat("a", 64)
	p.aliases["rich-menu-tab-one"] = "old"
	if err := Sync(context.Background(), api, blob, menus, false); err != nil || p.aliases["rich-menu-tab-one"] == "old" || p.menus["old"] == "" {
		t.Fatal("unapproved reset changed managed resources")
	}
}

func TestSyncRemovesObsoleteAliasWithoutRebuildingCurrentMenus(t *testing.T) {
	p, api, blob, menus := publicationFixture(t)
	if err := Sync(context.Background(), api, blob, menus, false); err != nil {
		t.Fatal(err)
	}
	p.aliases["obsolete-entry"] = p.aliases["rich-menu-tab-one"]
	writes, creates := p.writes, p.creates
	if err := Sync(context.Background(), api, blob, menus, false); err != nil || p.writes != writes || p.aliases["obsolete-entry"] == "" {
		t.Fatal("unapproved alias removal caused a write")
	}
	if err := Sync(context.Background(), api, blob, menus, true); err != nil || p.aliases["obsolete-entry"] != "" || p.creates != creates {
		t.Fatalf("obsolete alias reset rebuilt a current menu: %v", err)
	}
}

func TestSyncDoesNotRedirectUnmanagedDesiredAlias(t *testing.T) {
	p, api, blob, menus := publicationFixture(t)
	p.menus["foreign"] = "managed-by-another-tool"
	p.aliases["rich-menu-tab-one"] = "foreign"

	err := Sync(context.Background(), api, blob, menus, true)
	if err == nil || p.aliases["rich-menu-tab-one"] != "foreign" || p.menus["foreign"] == "" || p.writes != 0 {
		t.Fatal("unmanaged desired alias was overridden")
	}
}

func TestSyncRemovesPrivateGridAndItsAliases(t *testing.T) {
	p, api, blob, menus := publicationFixture(t)
	p.menus["private"] = "managed-rich-menu-private-" + strings.Repeat("a", 64)
	p.images["private"] = true
	p.aliases["rich-menu-private"] = "private"
	p.aliases["rich-menu-functions"] = "private"
	p.aliases["attendance-in"] = "private"
	if err := Sync(context.Background(), api, blob, menus, true); err != nil {
		t.Fatal(err)
	}
	if p.menus["private"] != "" || p.aliases["attendance-in"] != "" || p.aliases["rich-menu-private"] != "" || p.aliases["rich-menu-functions"] != "" {
		t.Fatalf("old private grid or alias retained: %+v", p)
	}
}

func TestPreservedPublicationVerifiesImageAndWireActions(t *testing.T) {
	p, api, blob, menus := publicationFixture(t)
	menus[0].Request.Areas = []messaging_api.RichMenuArea{{Action: &messaging_api.UriAction{Uri: "https://example.org/"}}}
	if err := Sync(context.Background(), api, blob, menus, false); err != nil {
		t.Fatal(err)
	}
	id := p.aliases[menus[0].Alias]
	p.data[id] = "wrong image"
	if err := Sync(context.Background(), api, blob, menus, false); err == nil {
		t.Fatal("accepted different image bytes")
	}
	p.data[id] = string(menus[0].Image)
	var def map[string]any
	if err := json.Unmarshal(p.defs[id], &def); err != nil {
		t.Fatal(err)
	}
	def["chatBarText"] = "changed"
	p.defs[id], _ = json.Marshal(def)
	if err := Sync(context.Background(), api, blob, menus, false); err == nil {
		t.Fatal("accepted different definition")
	}
}
