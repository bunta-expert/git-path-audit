package source

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
)

// Tree reads recursive paths from a verified Git tree-ish.
type Tree struct {
	Repository string
	Revision   string
}

func (Tree) Kind() string { return "tree" }

func (s Tree) Read(ctx context.Context, emit func([]byte) error) error {
	runner := gitRunner{s.Repository}
	resolved, err := runner.output(ctx, "rev-parse", "--verify", "--end-of-options", s.Revision+"^{tree}")
	if err != nil {
		return err
	}
	oid := strings.TrimSpace(string(resolved))
	if (len(oid) != 40 && len(oid) != 64) || !validHex(oid) {
		return fmt.Errorf("git rev-parse returned an invalid object ID")
	}
	data, err := runner.output(ctx, "ls-tree", "-r", "-z", "--full-tree", "--name-only", oid)
	if err != nil {
		return err
	}
	return emitNULTerminated(data, emit)
}

func validHex(value string) bool {
	_, err := hex.DecodeString(value)
	return err == nil
}
