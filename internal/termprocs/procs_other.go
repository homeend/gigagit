//go:build !linux

package termprocs

func list(int) ([]Proc, error) { return nil, ErrUnsupported }

func args(int) ([]string, error) { return nil, ErrUnsupported }
