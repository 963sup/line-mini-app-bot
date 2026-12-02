package command

import (
	"context"
	"strings"

	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectport "github.com/963sup/line-mini-app-bot/internal/business/object/application/port"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/object/domain/service"
	"github.com/963sup/line-mini-app-bot/internal/business/object/domain/template"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

func NormalizeTemplate(in objectdto.TemplateCreation) (objectdto.TemplateCreation, error) {
	definition, err := service.NormalizeTemplate(service.Definition{Name: in.Name, Nodes: in.Nodes})
	if err != nil {
		return objectdto.TemplateCreation{}, err
	}
	in.Name, in.Nodes = definition.Name, definition.Nodes
	return in, nil
}

func CreateTemplate(ctx context.Context, store objectport.TemplateStore, r repositorydto.ContentScope, actor string, key string, in objectdto.TemplateCreation) (objectdto.Template, error) {
	if store == nil {
		return objectdto.Template{}, objectentity.ErrUnavailable
	}
	if !creationKey.MatchString(key) {
		return objectdto.Template{}, objectentity.ErrInput
	}
	in, e := NormalizeTemplate(in)
	if e != nil {
		return objectdto.Template{}, e
	}
	return store.CreateTemplate(ctx, r, actor, key, in)
}

func InstantiateTemplate(ctx context.Context, store objectport.TemplateStore, r repositorydto.ContentScope, actor string, id string, key string, parentID string, edits ...[]template.Node) (objectdto.TemplateInstance, error) {
	if store == nil {
		return objectdto.TemplateInstance{}, objectentity.ErrUnavailable
	}
	snapshot, err := store.GetTemplate(ctx, r, actor, id)
	if err != nil {
		return objectdto.TemplateInstance{}, err
	}
	nodes, plan, err := service.PlanTemplateInstance(snapshot.Version, service.Definition{Name: snapshot.Name, Nodes: snapshot.Nodes}, edits...)
	if err != nil {
		return objectdto.TemplateInstance{}, err
	}
	if len(edits) != 0 {
		return store.InstantiateTemplate(ctx, r, actor, key, snapshot, parentID, plan, nodes)
	}
	return store.InstantiateTemplate(ctx, r, actor, key, snapshot, parentID, plan)
}

func InstantiatePersonalTemplate(ctx context.Context, store objectport.PersonalTemplateStore, r repositorydto.ContentScope, actor string, id string, key string, parentID string, edits []template.Node, versions ...int64) (objectdto.TemplateInstance, error) {
	if store == nil {
		return objectdto.TemplateInstance{}, objectentity.ErrUnavailable
	}
	// Normalize only editable values before computing the retry fingerprint.
	retained := make([]template.Node, len(edits))
	for i, n := range edits {
		retained[i] = template.Node{ID: n.ID, ParentID: n.ParentID, Name: n.Name, Quantity: n.Quantity, Unit: n.Unit}
	}
	confirmed, err := NormalizeTemplate(objectdto.TemplateCreation{Name: "instance", Nodes: retained})
	if err != nil {
		return objectdto.TemplateInstance{}, err
	}
	version := int64(1)
	if len(versions) > 0 {
		version = versions[0]
	}
	if version < 1 {
		return objectdto.TemplateInstance{}, objectentity.ErrInput
	}
	return store.InstantiatePersonalTemplate(ctx, r, actor, id, key, parentID, confirmed.Nodes, version)
}

func CreatePersonalTemplate(ctx context.Context, store objectport.PersonalTemplateStore, actor string, key string, in objectdto.TemplateCreation) (objectdto.Template, error) {
	if actor == "" || !creationKey.MatchString(key) || (in.TemplateID == "") != (in.BaseVersion == 0) || in.BaseVersion < 0 || (in.TemplateID != "" && !repositoryentity.ValidID(in.TemplateID)) {
		return objectdto.Template{}, objectentity.ErrInput
	}
	if store == nil {
		return objectdto.Template{}, objectentity.ErrUnavailable
	}
	for _, n := range in.Nodes {
		if strings.TrimSpace(n.Quantity) != "" {
			return objectdto.Template{}, objectentity.ErrInput
		}
	}
	normalized, err := NormalizeTemplate(in)
	if err != nil {
		return objectdto.Template{}, err
	}
	return store.CreatePersonalTemplate(ctx, actor, key, normalized)
}
