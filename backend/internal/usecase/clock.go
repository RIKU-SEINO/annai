package usecase

import "time"

// Clock は、今の時刻を返す部品を表す。
type Clock interface {
	// Now は、今の時刻を返す。
	Now() time.Time
}
