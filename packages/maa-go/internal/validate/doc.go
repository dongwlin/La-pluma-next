// Package validate holds the pure-Go input checks of maa-go that do not depend
// on its public types: one string, one absolute path and one complete JSON
// object. Every failure wraps ErrInvalidInput; the public package decides which
// inputs to check.
package validate
