//go:build !windows

package main

import "os"

func sharingViolation(error) bool { return false }

func publishNew(from, to string) error { return os.Link(from, to) }
