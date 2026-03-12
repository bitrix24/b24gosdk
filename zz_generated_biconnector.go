package b24gosdk

import (
	"context"
	"encoding/json"
)

type BiconnectorScope struct {
	core          *Core
	connector     *BiconnectorConnectorService
	dataset       *BiconnectorDatasetService
	datasetFields *BiconnectorDatasetFieldsService
	source        *BiconnectorSourceService
}

func newBiconnectorScope(core *Core) *BiconnectorScope {
	s := &BiconnectorScope{core: core}
	s.connector = &BiconnectorConnectorService{core: core}
	s.dataset = &BiconnectorDatasetService{core: core}
	s.datasetFields = &BiconnectorDatasetFieldsService{core: core}
	s.source = &BiconnectorSourceService{core: core}
	return s
}

func (s *BiconnectorScope) Connector() *BiconnectorConnectorService {
	return s.connector
}

func (s *BiconnectorScope) Dataset() *BiconnectorDatasetService {
	return s.dataset
}

func (s *BiconnectorScope) DatasetFields() *BiconnectorDatasetFieldsService {
	return s.datasetFields
}

func (s *BiconnectorScope) Source() *BiconnectorSourceService {
	return s.source
}

type BiconnectorConnectorService struct {
	core *Core
}

func (s *BiconnectorConnectorService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.connector.add", params)
}

func (s *BiconnectorConnectorService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.connector.delete", params)
}

func (s *BiconnectorConnectorService) Fields(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.connector.fields", params)
}

func (s *BiconnectorConnectorService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.connector.get", params)
}

func (s *BiconnectorConnectorService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.connector.list", params)
}

func (s *BiconnectorConnectorService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.connector.update", params)
}

type BiconnectorDatasetService struct {
	core *Core
}

func (s *BiconnectorDatasetService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.dataset.add", params)
}

func (s *BiconnectorDatasetService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.dataset.delete", params)
}

func (s *BiconnectorDatasetService) Fields(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.dataset.fields", params)
}

func (s *BiconnectorDatasetService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.dataset.get", params)
}

func (s *BiconnectorDatasetService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.dataset.list", params)
}

func (s *BiconnectorDatasetService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.dataset.update", params)
}

type BiconnectorDatasetFieldsService struct {
	core *Core
}

func (s *BiconnectorDatasetFieldsService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.dataset.fields.update", params)
}

type BiconnectorSourceService struct {
	core *Core
}

func (s *BiconnectorSourceService) Add(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.source.add", params)
}

func (s *BiconnectorSourceService) Delete(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.source.delete", params)
}

func (s *BiconnectorSourceService) Fields(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.source.fields", params)
}

func (s *BiconnectorSourceService) Get(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.source.get", params)
}

func (s *BiconnectorSourceService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.source.list", params)
}

func (s *BiconnectorSourceService) Update(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "biconnector.source.update", params)
}
