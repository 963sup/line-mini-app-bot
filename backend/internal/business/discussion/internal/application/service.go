package application

import (
	"github.com/963sup/line-mini-app-bot/internal/business/discussion/internal/application/command"
	discussionport "github.com/963sup/line-mini-app-bot/internal/business/discussion/internal/application/port"
	"github.com/963sup/line-mini-app-bot/internal/business/discussion/internal/application/query"
)

type (
	Commands = command.Service
	Queries  = query.Service
	Service  struct {
		Commands
		Queries
	}
)

func New(repositories discussionport.Repositories, store discussionport.Store) *Service {
	access := discussionport.Access{Repositories: repositories, Store: store}
	return &Service{command.Service{Access: access}, query.Service{Access: access}}
}
