//go:build !windows

package pathresolve

func Directory(path string) (string, error) { return path, nil }
