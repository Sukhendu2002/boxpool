//go:build !darwin

package vault

// Default keeps vault keys in files.
var Default Keys = Files{}
