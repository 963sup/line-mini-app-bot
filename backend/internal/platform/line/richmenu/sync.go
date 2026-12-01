// Package richmenu synchronizes LINE menus supplied by the navigation owner.
package richmenu

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"reflect"
	"regexp"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

type Menu struct {
	Alias   string
	Request *messaging_api.RichMenuRequest
	Image   []byte
}

var (
	aliasName       = regexp.MustCompile(`^rich-menu-[a-z0-9-]{1,22}$`)
	managedMenuName = regexp.MustCompile(`^managed-rich-menu-[a-z0-9-]+-[0-9a-f]{64}$`)
)

// Sync replaces superseded managed menus before publishing the desired set.
// The caller must serialize publications for the channel.
// menus[0] becomes the default. Clients are copied before setting their context.
// Reset must be explicitly allowed when existing managed resources would be removed.
func Sync(ctx context.Context, api *messaging_api.MessagingApiAPI, blob *messaging_api.MessagingApiBlobAPI, menus []Menu, allowReset bool) error {
	if api == nil || blob == nil || len(menus) == 0 {
		return errors.New("rich menu clients and menus are required")
	}
	client, imagesClient := *api, *blob
	client.WithContext(ctx)
	imagesClient.WithContext(ctx)
	api, blob = &client, &imagesClient
	desired := make([]Menu, len(menus))
	seen := map[string]bool{}
	for i, menu := range menus {
		if !aliasName.MatchString(menu.Alias) || seen[menu.Alias] || menu.Request == nil {
			return errors.New("invalid or duplicate rich menu alias")
		}
		seen[menu.Alias] = true
		if len(menu.Image) == 0 || len(menu.Image) > 1<<20 {
			return errors.New("rich menu image must be at most 1 MiB")
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(menu.Image))
		if err != nil || (format != "jpeg" && format != "png") || config.Width < 800 || config.Width > 2500 || config.Height < 250 || config.Width*100 < config.Height*145 {
			return errors.New("rich menu image must be a PNG or JPEG within LINE dimension limits")
		}
		if size := menu.Request.Size; size == nil || int(size.Width) != config.Width || int(size.Height) != config.Height {
			return fmt.Errorf("rich menu %s request size does not match image", menu.Alias)
		}
		data, err := json.Marshal(menu.Request)
		if err != nil {
			return err
		}
		h := sha256.New()
		h.Write(data)
		h.Write(menu.Image)
		request := *menu.Request
		request.Name = fmt.Sprintf("managed-%s-%x", menu.Alias, h.Sum(nil))
		desired[i] = Menu{Alias: menu.Alias, Request: &request, Image: menu.Image}
	}
	list, err := api.GetRichMenuList()
	if err != nil {
		return err
	}
	aliases, err := api.GetRichMenuAliasList()
	if err != nil {
		return err
	}
	managedIDs := map[string]bool{}
	for _, menu := range list.Richmenus {
		if managedMenuName.MatchString(menu.Name) {
			managedIDs[menu.RichMenuId] = true
		}
	}
	// Do not take over an alias owned by another publisher.
	for _, existing := range aliases.Aliases {
		if seen[existing.RichMenuAliasId] && !managedIDs[existing.RichMenuId] {
			return fmt.Errorf("rich menu alias %q points to an unmanaged menu", existing.RichMenuAliasId)
		}
	}
	ids := map[string]string{}
	for _, menu := range desired {
		hasImage := false
		for _, existing := range list.Richmenus {
			if existing.Name != menu.Request.Name {
				continue
			}
			response, imageResponse, err := blob.GetRichMenuImageWithHttpInfo(existing.RichMenuId)
			if err != nil && (response == nil || response.StatusCode != http.StatusNotFound) {
				return err
			}
			if imageResponse != nil && imageResponse.Body != nil {
				_ = imageResponse.Body.Close()
			}
			ids[menu.Alias] = existing.RichMenuId
			hasImage = err == nil
			break
		}
		if hasImage {
			continue
		}
		if ids[menu.Alias] == "" {
			created, err := api.CreateRichMenu(menu.Request)
			if err != nil {
				return err
			}
			if created == nil || created.RichMenuId == "" {
				return errors.New("LINE returned no rich menu ID")
			}
			ids[menu.Alias] = created.RichMenuId
		}
		_, format, _ := image.DecodeConfig(bytes.NewReader(menu.Image))
		if _, err := blob.SetRichMenuImage(ids[menu.Alias], "image/"+format, bytes.NewReader(menu.Image)); err != nil {
			return fmt.Errorf("upload rich menu image %s: %w", menu.Alias, err)
		}
	}
	for _, menu := range desired {
		remote, err := api.GetRichMenu(ids[menu.Alias])
		if err != nil {
			return err
		}
		// Decode both sides using the response model: SDK request and response
		// actions can represent the same wire fields with different Go types.
		payload, err := json.Marshal(menu.Request)
		if err != nil {
			return err
		}
		var want messaging_api.RichMenuResponse
		if err := json.Unmarshal(payload, &want); err != nil {
			return err
		}
		want.RichMenuId = ids[menu.Alias]
		if !reflect.DeepEqual(remote, &want) {
			return fmt.Errorf("rich menu definition mismatch: %s", menu.Alias)
		}
		res, err := blob.GetRichMenuImage(ids[menu.Alias])
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, int64(len(menu.Image))+1))
		_ = res.Body.Close()
		if err != nil || !bytes.Equal(data, menu.Image) {
			return fmt.Errorf("rich menu image mismatch: %s", menu.Alias)
		}
	}
	for _, menu := range desired {
		found := false
		for _, existing := range aliases.Aliases {
			if existing.RichMenuAliasId != menu.Alias {
				continue
			}
			found = true
			if existing.RichMenuId != ids[menu.Alias] {
				if _, err := api.UpdateRichMenuAlias(menu.Alias, &messaging_api.UpdateRichMenuAliasRequest{RichMenuId: ids[menu.Alias]}); err != nil {
					return fmt.Errorf("update rich menu alias %s: %w", menu.Alias, err)
				}
			}
		}
		if !found {
			if _, err := api.CreateRichMenuAlias(&messaging_api.CreateRichMenuAliasRequest{RichMenuAliasId: menu.Alias, RichMenuId: ids[menu.Alias]}); err != nil {
				return err
			}
		}
	}
	defaultID := ids[desired[0].Alias]
	response, current, err := api.GetDefaultRichMenuIdWithHttpInfo()
	if err != nil && (response == nil || response.StatusCode != http.StatusNotFound) {
		return err
	}
	if current == nil || current.RichMenuId != defaultID {
		if _, err := api.SetDefaultRichMenu(defaultID); err != nil {
			return err
		}
	}
	for _, menu := range desired {
		actual, err := api.GetRichMenuAlias(menu.Alias)
		if err != nil || actual.RichMenuId != ids[menu.Alias] {
			return errors.New("alias readback mismatch")
		}
	}
	actual, err := api.GetDefaultRichMenuId()
	if err != nil || actual.RichMenuId != defaultID {
		return errors.New("default readback mismatch")
	}
	if !allowReset {
		return nil
	}
	aliases, err = api.GetRichMenuAliasList()
	if err != nil {
		return err
	}
	_, err = removeOldMenus(api, list, aliases, desired, managedIDs, seen, allowReset)
	return err
}

func removeOldMenus(api *messaging_api.MessagingApiAPI, list *messaging_api.RichMenuListResponse, aliases *messaging_api.RichMenuAliasListResponse, desired []Menu, managedIDs, desiredAliases map[string]bool, allowReset bool) (bool, error) {
	if !allowReset {
		return false, nil
	}
	wanted := make(map[string]bool, len(desired))
	for _, menu := range desired {
		wanted[menu.Request.Name] = true
	}
	old := make(map[string]bool)
	for _, menu := range list.Richmenus {
		if managedMenuName.MatchString(menu.Name) && !wanted[menu.Name] {
			old[menu.RichMenuId] = true
		}
	}
	var obsoleteAliases []string
	for _, alias := range aliases.Aliases {
		if desiredAliases[alias.RichMenuAliasId] && old[alias.RichMenuId] {
			return false, errors.New("current alias still references obsolete menu")
		}
		if managedIDs[alias.RichMenuId] && !desiredAliases[alias.RichMenuAliasId] {
			obsoleteAliases = append(obsoleteAliases, alias.RichMenuAliasId)
		}
	}
	for _, alias := range obsoleteAliases {
		if _, err := api.DeleteRichMenuAlias(alias); err != nil {
			return false, fmt.Errorf("delete old rich menu alias %q: %w", alias, err)
		}
	}
	if len(old) == 0 {
		return len(obsoleteAliases) > 0, nil
	}
	response, current, err := api.GetDefaultRichMenuIdWithHttpInfo()
	if err != nil && (response == nil || response.StatusCode != http.StatusNotFound) {
		return false, err
	}
	if current != nil && old[current.RichMenuId] {
		return false, errors.New("obsolete rich menu is still the default")
	}
	for id := range old {
		if _, err := api.DeleteRichMenu(id); err != nil {
			return false, fmt.Errorf("delete old rich menu %s: %w", id, err)
		}
	}
	remaining, err := api.GetRichMenuList()
	if err != nil {
		return false, err
	}
	for _, menu := range remaining.Richmenus {
		if old[menu.RichMenuId] {
			return false, fmt.Errorf("old rich menu still present: %s", menu.RichMenuId)
		}
	}
	return true, nil
}
