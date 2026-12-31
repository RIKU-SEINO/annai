package config

import "log/slog"

// redacted は、秘密の値の代わりに出す文字列を表す。
const redacted = "[redacted]"

// Secret は、ログや文字列に出してはいけない値を表す。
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

// String は、値を隠した文字列を返す。
func (s Secret) String() string {
	return redacted
}

// GoString は、%#v で書いたときも値を隠した文字列を返す。
func (s Secret) GoString() string {
	return redacted
}

// LogValue は、値を隠したログの値を返す。
func (s Secret) LogValue() slog.Value {
	return slog.StringValue(redacted)
}
