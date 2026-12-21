//go:build !windows

package app

// watchAltTab and unwatchAltTab do nothing off Windows, which alone has the thumbnail.
func (a *app) watchAltTab()   {}
func (a *app) unwatchAltTab() {}
