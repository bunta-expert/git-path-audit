package source

import "context"

// Staged reads added and modified paths from the index. With rename detection
// disabled, rename and copy destinations are represented as additions.
type Staged struct {
	Repository string
}

func (Staged) Kind() string { return "staged" }

func (s Staged) Read(ctx context.Context, emit func([]byte) error) error {
	data, err := (gitRunner{s.Repository}).output(ctx, "diff", "--cached", "--name-only", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", "--diff-filter=AM", "--ignore-submodules=none", "--no-relative", "--", ":(top)")
	if err != nil {
		return err
	}
	return emitNULTerminated(data, emit)
}
