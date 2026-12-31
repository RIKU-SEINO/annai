// Package system は、時計と ID の作り方を実装する。
package system

import (
	"time"

	"github.com/google/uuid"

	"github.com/RIKU-SEINO/annai/backend/internal/domain/run"
)

// Clock は、実際の時刻を返す usecase.Clock の実装を表す。
type Clock struct{}

// Now は、今の時刻を返す。
func (Clock) Now() time.Time { return time.Now() }

// IDGenerator は、UUID v4 で ID を作る run.IDGenerator の実装を表す。
type IDGenerator struct{}

var _ run.IDGenerator = IDGenerator{}

// NewID は、UUID v4 の ID を生成する。
func (IDGenerator) NewID() run.ID { return run.ID(uuid.NewString()) }
