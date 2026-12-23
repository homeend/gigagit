//go:build !linux

package termprocs

func list(int) ([]Proc, error) { return nil, ErrUnsupported }
