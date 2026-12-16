//go:build !dev

package web

const demoMail = false

func readLetter(string) (string, string, error) { return "", "", nil }
