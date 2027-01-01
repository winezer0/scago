package npmworkspace

import (
	"context"
	"errors"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
)

// Retention only uses an already decoded manifest in the bounded snapshot cache.
// Partial locks already own their facts and declarations. Interrupted work and
// exhausted budgets never authorize a new parse pass, even with cached bytes.
func (s *scan) canRetainManifest(name string, lock inventory.Result, err error) bool {
	_, readable := s.manifests[name]
	return readable && lock.Status == inventory.StatusFailed && err != nil && s.ctx.Err() == nil &&
		!errors.Is(err, ErrLimit) && !errors.Is(err, npmlock.ErrLimit) &&
		!errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}
