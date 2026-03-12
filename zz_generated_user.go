package b24gosdk

import (
	"context"
	"encoding/json"
)

type UserScope struct {
	core *Core
}

func newUserScope(core *Core) *UserScope {
	s := &UserScope{core: core}
	return s
}

func (s *UserScope) Current(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "user.current", params)
}
