//go:build !windows

package main

import "os"

func publishNew(from, to string) error { return os.Link(from, to) }
