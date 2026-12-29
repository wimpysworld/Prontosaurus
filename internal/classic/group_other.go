//go:build !linux

package classic

// portGroup returns an empty text, because only Linux gives ports to a group
// that a person can join.
func portGroup(string) string { return "" }
