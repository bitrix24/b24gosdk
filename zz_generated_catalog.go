package b24gosdk

import (
	"context"
	"encoding/json"
)

type CatalogScope struct {
	core            *Core
	catalog         *CatalogCatalogService
	document        *CatalogDocumentService
	documentElement *CatalogDocumentElementService
	documentMode    *CatalogDocumentModeService
	product         *CatalogProductService
	store           *CatalogStoreService
}

func newCatalogScope(core *Core) *CatalogScope {
	s := &CatalogScope{core: core}
	s.catalog = &CatalogCatalogService{core: core}
	s.document = &CatalogDocumentService{core: core}
	s.documentElement = &CatalogDocumentElementService{core: core}
	s.documentMode = &CatalogDocumentModeService{core: core}
	s.product = &CatalogProductService{core: core}
	s.store = &CatalogStoreService{core: core}
	return s
}

func (s *CatalogScope) Catalog() *CatalogCatalogService {
	return s.catalog
}

func (s *CatalogScope) Document() *CatalogDocumentService {
	return s.document
}

func (s *CatalogScope) DocumentElement() *CatalogDocumentElementService {
	return s.documentElement
}

func (s *CatalogScope) DocumentMode() *CatalogDocumentModeService {
	return s.documentMode
}

func (s *CatalogScope) Product() *CatalogProductService {
	return s.product
}

func (s *CatalogScope) Store() *CatalogStoreService {
	return s.store
}

type CatalogCatalogService struct {
	core *Core
}

func (s *CatalogCatalogService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.catalog.get", params)
}

func (s *CatalogCatalogService) GetFields(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.catalog.getFields", params)
}

func (s *CatalogCatalogService) IsOffers(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.catalog.isOffers", params)
}

func (s *CatalogCatalogService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.catalog.list", params)
}

type CatalogDocumentService struct {
	core *Core
}

func (s *CatalogDocumentService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.add", params)
}

func (s *CatalogDocumentService) Cancel(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.cancel", params)
}

func (s *CatalogDocumentService) CancelList(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.cancelList", params)
}

func (s *CatalogDocumentService) Conduct(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.conduct", params)
}

func (s *CatalogDocumentService) ConductList(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.conductList", params)
}

func (s *CatalogDocumentService) Confirm(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.confirm", params)
}

func (s *CatalogDocumentService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.delete", params)
}

func (s *CatalogDocumentService) DeleteList(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.deleteList", params)
}

func (s *CatalogDocumentService) Fields(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.fields", params)
}

func (s *CatalogDocumentService) GetFields(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.getFields", params)
}

func (s *CatalogDocumentService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.list", params)
}

func (s *CatalogDocumentService) Unconfirm(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.unconfirm", params)
}

func (s *CatalogDocumentService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.update", params)
}

type CatalogDocumentElementService struct {
	core *Core
}

func (s *CatalogDocumentElementService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.element.add", params)
}

func (s *CatalogDocumentElementService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.element.delete", params)
}

func (s *CatalogDocumentElementService) Fields(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.element.fields", params)
}

func (s *CatalogDocumentElementService) GetFields(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.element.getFields", params)
}

func (s *CatalogDocumentElementService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.element.list", params)
}

func (s *CatalogDocumentElementService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.element.update", params)
}

type CatalogDocumentModeService struct {
	core *Core
}

func (s *CatalogDocumentModeService) Status(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.document.mode.status", params)
}

type CatalogProductService struct {
	core *Core
}

func (s *CatalogProductService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.product.add", params)
}

func (s *CatalogProductService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.product.delete", params)
}

type CatalogStoreService struct {
	core *Core
}

func (s *CatalogStoreService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "catalog.store.list", params)
}
