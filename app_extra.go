package b24gosdk

import (
	"context"
	"encoding/json"
)

// InstallFinish notifies Bitrix24 that app installation is complete.
//
// Note: in Bitrix24 this is typically called from the frontend (BX24.installFinish).
func (s *AppScope) InstallFinish(ctx context.Context, params any) (json.RawMessage, error) {
	return s.core.CallJSON(ctx, "installFinish", params)
}
