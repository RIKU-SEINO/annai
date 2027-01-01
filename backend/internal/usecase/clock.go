package usecase

import "time"

// Clock は、現在時刻を返すコンポーネントを表す。
type Clock interface {
	// Now は、現在時刻を返す。
	Now() time.Time
}
