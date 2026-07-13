package source

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
)

var errMissingNUL = errors.New("Git produced a non-NUL-terminated path stream")

// Stdin0 reads arbitrary NUL-delimited path records. A non-empty final record may omit NUL.
type Stdin0 struct {
	Reader io.Reader
}

func (Stdin0) Kind() string { return "stdin0" }

func (s Stdin0) Read(ctx context.Context, emit func([]byte) error) error {
	reader := bufio.NewReader(s.Reader)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		record, err := reader.ReadBytes(0)
		if len(record) > 0 {
			terminated := record[len(record)-1] == 0
			if terminated {
				record = record[:len(record)-1]
			}
			if errEmit := emit(record); errEmit != nil {
				return errEmit
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("read stdin0: %w", err)
		}
	}
}
