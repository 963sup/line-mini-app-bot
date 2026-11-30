package authentication

import (
	"context"
	"testing"
)

func TestUserID(t *testing.T) {
	ctx := context.Background()
	if UserID(ctx) != "" || UserID(WithPrincipal(ctx, Principal{ID: "actor"})) != "actor" {
		t.Fatal("unexpected user ID")
	}
}
