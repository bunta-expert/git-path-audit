package source

import "context"

// Index reads all tracked paths from the repository index.
type Index struct {
	Repository string
}

func (Index) Kind() string { return "index" }

func (s Index) Read(ctx context.Context, emit func([]byte) error) error {
	data, err := (gitRunner{s.Repository}).output(ctx, "ls-files", "-z", "--cached", "--full-name", "--", ":(top)")
	if err != nil {
		return err
	}
	return emitNULTerminated(data, emit)
}
