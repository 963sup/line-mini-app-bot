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
	"net/http"
	"regexp"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

type Menu struct {
	Alias   string
	Request *messaging_api.RichMenuRequest
	Image   []byte
}

var (
	aliasName       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	managedMenuName = regexp.MustCompile(`^managed-([a-z0-9-]+)-[0-9a-f]{64}$`)
)

// Sync replaces superseded managed menus before publishing the desired set.
// The caller must serialize publications for the channel.
// menus[0] becomes the default. Clients are copied before setting their context.
// The legacy map identifies retired aliases owned by this publisher.
func Sync(ctx context.Context, api *messaging_api.MessagingApiAPI, blob *messaging_api.MessagingApiBlobAPI, menus []Menu, legacy map[string]string) error {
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
	for old, target := range legacy {
		if !aliasName.MatchString(old) || seen[old] || !seen[target] {
			return fmt.Errorf("invalid legacy rich menu alias %q", old)
		}
	}
	list, err := api.GetRichMenuList()
	if err != nil {
		return err
	}
	aliases, err := api.GetRichMenuAliasList()
	if err != nil {
		return err
	}
	// Refuse an unmanaged retired alias before staging or changing the default.
	for _, existing := range aliases.Aliases {
		old := existing.RichMenuAliasId
		if seen[old] && !ownsDesiredManagedMenu(list, seen, existing.RichMenuId) {
			return fmt.Errorf("desired rich menu alias %q points to an unmanaged menu", old)
		}
		target, retired := legacy[old]
		if !retired {
			continue
		}
		if !ownsManagedMenu(list, old, existing.RichMenuId) && !ownsManagedMenu(list, target, existing.RichMenuId) &&
			!ownsLegacyManagedMenu(list, legacy, existing.RichMenuId) &&
			!ownsDesiredManagedMenu(list, seen, existing.RichMenuId) {
			return fmt.Errorf("legacy rich menu alias %q points to an unmanaged menu", old)
		}
	}
	if err := removeOldMenus(api, list, aliases, desired, legacy); err != nil {
		return err
	}
	list, err = api.GetRichMenuList()
	if err != nil {
		return err
	}
	aliases, err = api.GetRichMenuAliasList()
	if err != nil {
		return err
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
			return errors.New("image upload failed; live aliases unchanged")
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
					return errors.New("alias update failed; next publication can converge")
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
	return nil
}

func ownsManagedMenu(list *messaging_api.RichMenuListResponse, alias, id string) bool {
	for _, menu := range list.Richmenus {
		if menu.RichMenuId == id {
			match := managedMenuName.FindStringSubmatch(menu.Name)
			return match != nil && match[1] == alias
		}
	}
	return false
}

func ownsDesiredManagedMenu(list *messaging_api.RichMenuListResponse, desired map[string]bool, id string) bool {
	for alias := range desired {
		if ownsManagedMenu(list, alias, id) {
			return true
		}
	}
	return false
}

func ownsLegacyManagedMenu(list *messaging_api.RichMenuListResponse, legacy map[string]string, id string) bool {
	for alias := range legacy {
		if ownsManagedMenu(list, alias, id) {
			return true
		}
	}
	return false
}

func removeOldMenus(api *messaging_api.MessagingApiAPI, list *messaging_api.RichMenuListResponse, aliases *messaging_api.RichMenuAliasListResponse, desired []Menu, legacy map[string]string) error {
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
	for _, alias := range aliases.Aliases {
		if !old[alias.RichMenuId] && legacy[alias.RichMenuAliasId] == "" {
			continue
		}
		if _, err := api.DeleteRichMenuAlias(alias.RichMenuAliasId); err != nil {
			return fmt.Errorf("delete old rich menu alias %q: %w", alias.RichMenuAliasId, err)
		}
	}
	if len(old) == 0 {
		return nil
	}
	response, current, err := api.GetDefaultRichMenuIdWithHttpInfo()
	if err != nil && (response == nil || response.StatusCode != http.StatusNotFound) {
		return err
	}
	if current != nil && old[current.RichMenuId] {
		if _, err := api.CancelDefaultRichMenu(); err != nil {
			return err
		}
	}
	for id := range old {
		if _, err := api.DeleteRichMenu(id); err != nil {
			return fmt.Errorf("delete old rich menu %s: %w", id, err)
		}
	}
	return nil
}
