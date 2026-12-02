package entity

import (
	"errors"
	"regexp"

	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

var ErrNumberedCreation = errors.New("invalid numbered resource creation")

var ErrNumberExhausted = errors.New("repository resource numbers exhausted")

var resourceTypePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

var creationKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

var payloadHashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func ValidNumberedCreation(c repository.NumberedCreation) bool {
	return ValidID(c.RepositoryID) && ValidOwnerID(c.OwnerID) && c.ActorID != "" && len(c.ActorID) <= 256 &&
		resourceTypePattern.MatchString(c.ResourceType) && creationKeyPattern.MatchString(c.IdempotencyKey) && payloadHashPattern.MatchString(c.PayloadHash)
}

func ValidNumberedResource(r repository.NumberedResource) bool {
	return ValidID(r.RepositoryID) && ValidID(r.ResourceID) && resourceTypePattern.MatchString(r.ResourceType) &&
		r.Number > 0 && r.Number <= repository.MaxResourceNumber && !r.CreatedAt.IsZero()
}
