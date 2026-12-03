package domain

import (
	"errors"
	"strings"
	"time"
)

var ErrProfileNotFound = errors.New("profile not found")

type Preferences struct {
	Locale, TimeZone string
	Revision         int64
}

func DefaultPreferences() Preferences { return Preferences{Locale: "zh-TW", TimeZone: "Asia/Taipei"} }

func (p Preferences) Update(locale, zone *string) (Preferences, error) {
	if locale == nil && zone == nil {
		return p, ErrInvalidProfile
	}
	if locale != nil {
		p.Locale = *locale
	}
	if zone != nil {
		p.TimeZone = *zone
	}
	if p.Locale != "zh-TW" && p.Locale != "en-US" {
		return p, ErrInvalidProfile
	}
	if p.TimeZone == "" || len(p.TimeZone) > 64 || strings.HasPrefix(p.TimeZone, "/") || strings.Contains(p.TimeZone, "..") || p.TimeZone == "Local" {
		return p, ErrInvalidProfile
	}
	if _, err := time.LoadLocation(p.TimeZone); err != nil {
		return p, ErrInvalidProfile
	}
	return p, nil
}
