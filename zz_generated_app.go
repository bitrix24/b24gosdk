package b24gosdk

import (
	"context"
	"encoding/json"
)

type AppScope struct {
	core *Core
}

func newAppScope(core *Core) *AppScope {
	s := &AppScope{core: core}
	return s
}

func (s *AppScope) Info(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "app.info", params)
}
