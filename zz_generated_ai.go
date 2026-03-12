package b24gosdk

import (
	"context"
	"encoding/json"
)

type AIScope struct {
	core   *Core
	engine *AIEngineService
	prompt *AIPromptService
}

func newAIScope(core *Core) *AIScope {
	s := &AIScope{core: core}
	s.engine = &AIEngineService{core: core}
	s.prompt = &AIPromptService{core: core}
	return s
}

func (s *AIScope) Engine() *AIEngineService {
	return s.engine
}

func (s *AIScope) Prompt() *AIPromptService {
	return s.prompt
}

type AIEngineService struct {
	core *Core
}

func (s *AIEngineService) List(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "ai.engine.list", params)
}

func (s *AIEngineService) Register(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "ai.engine.register", params)
}

func (s *AIEngineService) Unregister(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "ai.engine.unregister", params)
}

type AIPromptService struct {
	core *Core
}

func (s *AIPromptService) Register(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "ai.prompt.register", params)
}

func (s *AIPromptService) Unregister(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "ai.prompt.unregister", params)
}
