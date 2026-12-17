package app

import "github.com/egoist/mygo"

// With no app running, the screen cannot be asked where the pointer is.
func init() { npCursor = func() mygo.Point { return mygo.Point{} } }
