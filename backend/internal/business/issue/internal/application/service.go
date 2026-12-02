package application

import (
	"github.com/963sup/line-mini-app-bot/internal/business/issue/internal/application/command"
	issueport "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/application/port"
	"github.com/963sup/line-mini-app-bot/internal/business/issue/internal/application/query"
)

type (
	Commands = command.Operations
	Queries  = query.Operations
	Service  struct {
		Commands
		Queries
	}
)

func New(repos issueport.Repositories, store issueport.Store) *Service {
	a := issueport.Access{Repositories: repos, Store: store}
	return &Service{Commands: command.Operations{Access: a}, Queries: query.Operations{Access: a}}
}
