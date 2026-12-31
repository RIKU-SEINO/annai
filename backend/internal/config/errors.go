package config

import "fmt"

// Error は、環境変数の値の誤りを表す。
type Error struct {
	// Key は、環境変数の名前を表す。
	Key string
	// Reason は、値が受け付けられない理由を表す。秘密の値は入れない。
	Reason string
}

// Error は、エラーの文を返す。
func (e *Error) Error() string {
	return fmt.Sprintf("config: invalid environment variable (key=%s): %s", e.Key, e.Reason)
}
