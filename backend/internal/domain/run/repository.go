package run

import "context"

// Repository は、Run の保存先を表す。
type Repository interface {
	// Get は、id の Run を返す。
	// 存在しないときは、ErrNotFound を返す。
	Get(ctx context.Context, id ID) (*Run, error)
	// Save は、Version を1つ上げて Run を保存する。
	// Version が 0 で同じ ID がすでにあるときと、保存済みの Version と違うときは、ErrConflict を返す。
	Save(ctx context.Context, r *Run) error
}
