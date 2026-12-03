package domain

import (
	"testing"
)

func TestCurrentByline(t *testing.T) {
	p := Profile{Attribution: Attribution{Handle: "site-member", DisplayName: "Shown"}, Bio: "private to profile view", Visible: true, Revision: 1}
	byline := p.Byline(true, true)
	if byline == nil || *byline != p.Attribution {
		t.Fatalf("byline: %+v", byline)
	}
	p.DisplayName = "Renamed"
	if p.Byline(true, true).DisplayName != "Renamed" {
		t.Fatal("old display name retained")
	}
	if p.Byline(false, true) != nil || p.Byline(true, false) != nil {
		t.Fatal("inactive or anonymous audience")
	}
	p.Visible = false
	if p.Byline(true, true) != nil {
		t.Fatal("withheld profile disclosed")
	}
}
