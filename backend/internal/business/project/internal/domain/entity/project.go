package entity

import (
	"errors"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/resourceid"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
)

func ValidTypedOwner(kind, id string) bool {
	return kind == "user" && identity.ValidUserID(id) || kind == "organization" && organization.ValidID(id)
}

var ErrInput = errors.New("invalid project input")

var ErrForbidden = errors.New("project permission denied")

var ErrConflict = errors.New("version conflict")

var ErrCreationConflict = errors.New("creation key conflict")

var ErrUnavailable = errors.New("project unavailable")

var ErrSourceUnavailable = errors.New("project source unavailable")

type (
	Field struct {
		ID, Name string
		Options  []string
	}
	View     struct{ ID, Name, FieldID string }
	Settings struct {
		Fields []Field
		Views  []View
	}
)

func (s Settings) Valid() bool {
	if len(s.Fields) > 32 || len(s.Views) > 32 {
		return false
	}
	label := func(name string) bool {
		return name != "" && name == strings.TrimSpace(name) && utf8.ValidString(name) && utf8.RuneCountInString(name) <= 80
	}
	fields, views := map[string]bool{}, map[string]bool{}
	for _, f := range s.Fields {
		if !ValidID(f.ID) || fields[f.ID] || !label(f.Name) || len(f.Options) > 32 {
			return false
		}
		fields[f.ID] = true
		options := map[string]bool{}
		for _, o := range f.Options {
			if options[o] || !label(o) {
				return false
			}
			options[o] = true
		}
	}
	for _, v := range s.Views {
		if !ValidID(v.ID) || views[v.ID] || !label(v.Name) || !fields[v.FieldID] {
			return false
		}
		views[v.ID] = true
	}
	return true
}

type Project struct {
	Grants                                                   []Grant
	Visibility                                               string
	BaseRole                                                 Role
	ViewerRole                                               Role
	ViewerID                                                 string
	Settings                                                 Settings
	ID, DefaultRepositoryID, OwnerID, Title, Body, CreatorID string
	LinkedRepositoryIDs                                      []string
	SourceAvailable                                          bool
	Version                                                  int64
	CreatedAt, UpdatedAt                                     time.Time
}

func (v Project) CanEdit(actor string) bool {
	return actor != "" && actor == v.ViewerID && v.ViewerRole.CanWrite()
}

type Content struct{ Title, Body, DefaultRepositoryID, CopyOwnerType, CopyOwnerID, CopyProjectID string }

type Update struct {
	Settings *Settings
	Content
	ExpectedVersion                      int64
	LinkRepositoryID, UnlinkRepositoryID string
	ItemArchived                         *bool
	ItemID, ItemStatus                   string
}

func Normalize(c Content) (Content, error) {
	c.Title = strings.TrimSpace(c.Title)
	c.Body = strings.TrimSpace(c.Body)
	if !utf8.ValidString(c.Title) || !utf8.ValidString(c.Body) || c.Title == "" || utf8.RuneCountInString(c.Title) > 120 || utf8.RuneCountInString(c.Body) > 8000 {
		return Content{}, ErrInput
	}
	return c, nil
}

func CheckUpdate(current Project, actor string, version int64) error {
	if !current.CanEdit(actor) {
		return ErrForbidden
	}
	if version < 1 {
		return ErrInput
	}
	if current.Version != version {
		return ErrConflict
	}
	return nil
}

func ApplyUpdate(current Project, actor string, input Update) (Project, error) {
	if e := CheckUpdate(current, actor, input.ExpectedVersion); e != nil {
		return Project{}, e
	}
	c, e := Normalize(input.Content)
	if e != nil {
		return Project{}, e
	}
	settingsChanged := false
	if input.Settings != nil {
		if !input.Settings.Valid() {
			return Project{}, ErrInput
		}
		settingsChanged = !reflect.DeepEqual(*input.Settings, current.Settings)
		current.Settings = *input.Settings
	}
	if !settingsChanged && c.Title == current.Title && c.Body == current.Body {
		return current, nil
	}
	if current.Version >= MaxVersion {
		return Project{}, ErrConflict
	}
	current.Title = c.Title
	current.Body = c.Body
	current.Version++
	return current, nil
}

type Source struct{ ID, OwnerType, OwnerID string }

const MaxVersion int64 = 1<<53 - 1

func ValidID(id string) bool { return resourceid.Valid(id) }
