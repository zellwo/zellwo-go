package zellwo

import (
	"bytes"
	"encoding/json"
	"errors"
)

// Ptr supplies an optional value, including false, zero, and empty slices.
func Ptr[T any](value T) *T { return &value }

// Bool supplies an optional boolean.
func Bool(value bool) *bool { return Ptr(value) }

// Nullable represents a supplied value or explicit JSON null. A nil pointer field is omitted.
type Nullable[T any] struct {
	value *T
}

// Value supplies a value for a nullable request field.
func Value[T any](value T) *Nullable[T] { return &Nullable[T]{value: &value} }

// Null supplies an explicit null for a nullable request field.
func Null[T any]() *Nullable[T] { return &Nullable[T]{} }

// Get returns the supplied value and whether it is non-null.
func (v Nullable[T]) Get() (T, bool) {
	if v.value == nil {
		var zero T
		return zero, false
	}
	return *v.value, true
}

func (v Nullable[T]) MarshalJSON() ([]byte, error) { return json.Marshal(v.value) }

func (v *Nullable[T]) UnmarshalJSON(data []byte) error {
	return decode(data, &v.value)
}

// Decimal preserves the exact text of an input price. It encodes as a JSON string by default.
type Decimal struct {
	text   string
	number bool
}

// DecimalString supplies a quoted decimal price.
func DecimalString(value string) Decimal { return Decimal{text: value} }

// DecimalNumber supplies an unquoted JSON decimal price.
func DecimalNumber(value json.Number) Decimal { return Decimal{text: value.String(), number: true} }

// String returns the decimal text.
func (v Decimal) String() string { return v.text }

func (v Decimal) MarshalJSON() ([]byte, error) {
	if v.number {
		return json.Marshal(json.Number(v.text))
	}
	return json.Marshal(v.text)
}

func (v *Decimal) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		v.number = false
		return json.Unmarshal(data, &v.text)
	}
	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil {
		return err
	}
	*v = DecimalNumber(number)
	return nil
}

func decode(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode(target)
}

func marshalExtras(value any, extra map[string]any, reserved []string) ([]byte, error) {
	body, err := json.Marshal(value)
	if err != nil || len(extra) == 0 {
		return body, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, err
	}
	for name, value := range extra {
		if contains(reserved, name) {
			return nil, errors.New("event extras use a reserved field")
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		fields[name] = raw
	}
	return json.Marshal(fields)
}

func unmarshalExtras(body []byte, value any, reserved []string) (map[string]any, error) {
	if err := decode(body, value); err != nil {
		return nil, err
	}
	var extra map[string]any
	if err := decode(body, &extra); err != nil {
		return nil, err
	}
	for _, name := range reserved {
		delete(extra, name)
	}
	return extra, nil
}

func contains(values []string, name string) bool {
	for _, value := range values {
		if value == name {
			return true
		}
	}
	return false
}
