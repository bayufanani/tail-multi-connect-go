//go:build windows || linux

package main

import "github.com/energye/systray"

func (c *client) runDesktop(ready func()) { systray.Run(ready, func() {}) }
func (c *client) trayClick()              { systray.SetOnClick(func(systray.IMenu) { c.show() }) }
