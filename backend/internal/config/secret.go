package config

import "log/slog"

// redacted は、秘密の値の代わりに出力する文字列を表す。
const redacted = "[redacted]"

// Secret は、ログや文字列に出力してはいけない値を表す。
type Secret struct {
	value string
}

// NewSecret は、Secret を生成する。
func NewSecret(value string) Secret {
	return Secret{value: value}
}

// Value は、秘密の値を返す。
func (s Secret) Value() string {
	return s.value
}

// IsEmpty は、値が空かどうかを返す。
func (s Secret) IsEmpty() bool {
	return s.value == ""
}

// String は、値をマスクした文字列を返す。
func (s Secret) String() string {
	return redacted
}

// GoString は、%#v で出力したときも値をマスクした文字列を返す。
func (s Secret) GoString() string {
	return redacted
}

// LogValue は、値をマスクしたログの値を返す。
func (s Secret) LogValue() slog.Value {
	return slog.StringValue(redacted)
}
