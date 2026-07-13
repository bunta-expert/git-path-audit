// Package source reads raw paths from Git plumbing commands or NUL-delimited input.
package source

import "context"

// Source emits raw paths and never reads file contents.
type Source interface {
	Kind() string
	Read(context.Context, func([]byte) error) error
}

func emitNULTerminated(data []byte, emit func([]byte) error) error {
	if len(data) == 0 {
		return nil
	}
	if data[len(data)-1] != 0 {
		return errMissingNUL
	}
	start := 0
	for i, b := range data {
		if b != 0 {
			continue
		}
		if err := emit(data[start:i]); err != nil {
			return err
		}
		start = i + 1
	}
	return nil
}
