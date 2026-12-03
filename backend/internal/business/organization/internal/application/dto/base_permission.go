package dto

import auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"

type BasePermission struct {
	Role    auth.RepositoryRole
	Version int64
}
