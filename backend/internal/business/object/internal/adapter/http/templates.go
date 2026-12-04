package objecthttp

import (
	"errors"
	"net/http"

	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/entity"

	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/dto"
	"github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/template"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func templateView(t objectdto.Template) publicapi.ObjectTemplate {
	nodes := make([]publicapi.ObjectTemplateNode, len(t.Nodes))
	for i, n := range t.Nodes {
		nodes[i] = publicapi.ObjectTemplateNode{Id: n.ID, Name: n.Name, ParentId: optional(n.ParentID), Description: optional(n.Description), Type: optional(publicapi.ObjectType(n.Type)), Quantity: optional(n.Quantity), Unit: optional(n.Unit)}
	}
	return publicapi.ObjectTemplate{Id: t.ID, RepositoryId: t.RepositoryID, Name: t.Name, CreatorId: t.CreatorID, Version: t.Version, Nodes: nodes, CreatedAt: t.CreatedAt}
}

func optional[T ~string](s T) *T {
	if s == "" {
		return nil
	}
	return &s
}

func (s *objectServer) CreateObjectTemplate(w http.ResponseWriter, r *http.Request, rid string, p publicapi.CreateObjectTemplateParams) {
	var in publicapi.ObjectTemplateCreation
	if !httptransport.ReadJSON(w, r, &in, "範本資料無效。") {
		return
	}
	nodes := make([]template.Node, len(in.Nodes))
	for i, n := range in.Nodes {
		nodes[i] = template.Node{ID: n.Id, ParentID: value(n.ParentId), Name: n.Name, Description: value(n.Description), Type: value(n.Type), Quantity: value(n.Quantity), Unit: value(n.Unit)}
	}
	actor := authentication.UserID(r.Context())
	input := objectdto.TemplateCreation{Name: in.Name, Nodes: nodes}
	if in.TemplateId != nil || in.BaseVersion != nil {
		if rid != "" || in.TemplateId == nil || in.BaseVersion == nil || *in.BaseVersion < 1 || *in.TemplateId == "" {
			writeTemplateError(w, objectentity.ErrInput)
			return
		}
		input.TemplateID = *in.TemplateId
		input.BaseVersion = *in.BaseVersion
	}
	var t objectdto.Template
	var e error
	if p.Scope != nil && *p.Scope == "personal" {
		t, e = s.service.CreatePersonalTemplate(r.Context(), actor, p.IdempotencyKey, input)
	} else {
		t, e = s.service.CreateTemplate(r.Context(), actor, rid, p.IdempotencyKey, input)
	}
	if !writeTemplateError(w, e) {
		httptransport.WriteJSON(w, 200, templateView(t))
	}
}

func (s *objectServer) ListObjectTemplates(w http.ResponseWriter, r *http.Request, rid string, p publicapi.ListObjectTemplatesParams) {
	actor := authentication.UserID(r.Context())
	var page objectdto.TemplatePage
	var e error
	if p.Scope != nil && *p.Scope == "personal" {
		page, e = s.service.ListPersonalTemplates(r.Context(), actor, value(p.Cursor))
	} else {
		page, e = s.service.ListTemplates(r.Context(), actor, rid, value(p.Cursor))
	}
	if writeTemplateError(w, e) {
		return
	}
	items := make([]publicapi.ObjectTemplate, len(page.Items))
	for i, t := range page.Items {
		items[i] = templateView(t)
	}
	httptransport.WriteJSON(w, 200, publicapi.ObjectTemplatePage{Items: items, NextCursor: page.NextCursor})
}

func (s *objectServer) GetObjectTemplate(w http.ResponseWriter, r *http.Request, rid, id string) {
	t, e := s.service.GetTemplate(r.Context(), authentication.UserID(r.Context()), rid, id)
	if !writeTemplateError(w, e) {
		httptransport.WriteJSON(w, 200, templateView(t))
	}
}

func (s *objectServer) InstantiateObjectTemplate(w http.ResponseWriter, r *http.Request, rid, id string, p publicapi.InstantiateObjectTemplateParams) {
	var in publicapi.ObjectTemplateInstantiation
	if !httptransport.ReadJSON(w, r, &in, "套用範本資料無效。") {
		return
	}
	var edits [][]template.Node
	if in.Nodes != nil {
		nodes := make([]template.Node, 0, len(*in.Nodes))
		for _, node := range *in.Nodes {
			nodes = append(nodes, template.Node{ID: node.Id, ParentID: value(node.ParentId), Name: node.Name, Quantity: value(node.Quantity), Unit: value(node.Unit)})
		}
		edits = append(edits, nodes)
	}
	actor := authentication.UserID(r.Context())
	var result objectdto.TemplateInstance
	var e error
	if p.Scope != nil && *p.Scope == "personal" {
		if len(edits) == 0 {
			writeTemplateError(w, objectentity.ErrInput)
			return
		}
		version := int64(1)
		if in.TemplateVersion != nil {
			version = *in.TemplateVersion
		}
		result, e = s.service.InstantiatePersonalTemplate(r.Context(), actor, rid, id, p.IdempotencyKey, value(in.ParentId), edits[0], version)
	} else {
		if in.TemplateVersion != nil && *in.TemplateVersion != 1 {
			writeTemplateError(w, objectentity.ErrInput)
			return
		}
		result, e = s.service.InstantiateTemplate(r.Context(), actor, rid, id, p.IdempotencyKey, value(in.ParentId), edits...)
	}
	if !writeTemplateError(w, e) {
		nodes := make([]publicapi.ObjectTemplateInstanceNode, len(result.Nodes))
		for i, n := range result.Nodes {
			nodes[i] = publicapi.ObjectTemplateInstanceNode{ObjectId: n.ObjectID, ParentId: n.ParentID, Name: n.Name}
		}
		httptransport.WriteJSON(w, 200, publicapi.ObjectTemplateInstance{Nodes: nodes, RootObjectId: result.RootObjectID, ObjectIds: result.ObjectIDs, TemplateId: result.TemplateID, TemplateVersion: result.TemplateVersion})
	}
}

func writeTemplateError(w http.ResponseWriter, e error) bool {
	if errors.Is(e, objectentity.ErrConflict) {
		httptransport.WriteRequestError(w, 409, "version_conflict", "範本已有新版，請返回範本庫重新選取。", false)
		return true
	}
	if errors.Is(e, objectentity.ErrInput) {
		httptransport.WriteRequestError(w, 400, "invalid_input", "請確認範本名稱、單一根節點與父子關係；最多100個節點、48,000 bytes，數量與單位須符合物件規則。", false)
		return true
	}
	return writeError(w, e)
}

func (s *objectServer) ListPersonalObjectTemplates(w http.ResponseWriter, r *http.Request, p publicapi.ListPersonalObjectTemplatesParams) {
	scope := publicapi.ListObjectTemplatesParamsScopePersonal
	s.ListObjectTemplates(w, r, "", publicapi.ListObjectTemplatesParams{Scope: &scope, Cursor: p.Cursor})
}

func (s *objectServer) CreatePersonalObjectTemplate(w http.ResponseWriter, r *http.Request, p publicapi.CreatePersonalObjectTemplateParams) {
	scope := publicapi.CreateObjectTemplateParamsScopePersonal
	s.CreateObjectTemplate(w, r, "", publicapi.CreateObjectTemplateParams{Scope: &scope, IdempotencyKey: p.IdempotencyKey})
}
