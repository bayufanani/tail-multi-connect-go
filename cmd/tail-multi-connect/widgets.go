package main

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

type C = layout.Context
type ink = color.NRGBA
type palette struct{ bg, side, fg, muted, line, accent, active, green, gray, danger ink }

func rgb(v uint32) ink { return ink{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255} }

var light = palette{rgb(0xffffff), rgb(0xf5f6f8), rgb(0x18181b), rgb(0x636371), rgb(0xe4e4e7), rgb(0x235bd9), rgb(0xe3ecff), rgb(0x16a34a), rgb(0xa1a1aa), rgb(0xc13441)}
var night = palette{rgb(0x111315), rgb(0x181a1d), rgb(0xf4f4f5), rgb(0xa1a1aa), rgb(0x303337), rgb(0x83b8ff), rgb(0x213351), rgb(0x4ade80), rgb(0x71717a), rgb(0xff8790)}

func mix(a, b ink, t float64) ink {
	f := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t + .5) }
	return ink{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B), A: f(a.A, b.A)}
}
func iconOf(b []byte) *widget.Icon {
	i, err := widget.NewIcon(b)
	if err != nil {
		panic(err)
	}
	return i
}

var glyph = map[string]*widget.Icon{
	"rename": iconOf(icons.EditorModeEdit),
	"system": iconOf(icons.HardwareDesktopWindows), "dark": iconOf(icons.ImageBrightness3), "light": iconOf(icons.ImageBrightness5),
	"add": iconOf(icons.ContentAdd), "all": iconOf(icons.DeviceStorage), "search": iconOf(icons.ActionSearch), "more": iconOf(icons.NavigationMoreHoriz),
	"copy": iconOf(icons.ContentContentCopy), "remove": iconOf(icons.ActionDelete), "phone": iconOf(icons.HardwareSmartphone), "brand": iconOf(icons.ActionSettingsEthernet),
}

type button struct {
	widget.Clickable
	hover   bool
	changed time.Time
}

func dp(g C, x int) int    { return g.Dp(unit.Dp(x)) }
func units(g C, n int) int { return int(math.Round(float64(n) / float64(g.Metric.PxPerDp))) }
func area(g C, x, y, w, h int, draw func(C)) {
	size := image.Pt(dp(g, max(0, w)), dp(g, max(0, h)))
	defer op.Offset(image.Pt(dp(g, x), dp(g, y))).Push(g.Ops).Pop()
	defer clip.Rect(image.Rectangle{Max: size}).Push(g.Ops).Pop()
	g.Constraints = layout.Exact(size)
	draw(g)
}
func rect(g C, x, y, w, h, r int, col ink) {
	paint.FillShape(g.Ops, col, clip.UniformRRect(image.Rect(dp(g, x), dp(g, y), dp(g, x+w), dp(g, y+h)), dp(g, r)).Op(g.Ops))
}
func symbol(g C, x, y, size int, id string, col ink) {
	area(g, x, y, size, size, func(g C) { glyph[id].Layout(g, col) })
}
func (v *view) label(g C, x, y, w, h, size int, s string, col ink, bold bool) {
	v.labelWithSuffix(g, x, y, w, h, size, s, "", col, bold)
}
func (v *view) labelWithSuffix(g C, x, y, w, h, size int, s, suffix string, col ink, bold bool) {
	area(g, x, y, w, h, func(g C) {
		l := material.Label(v.th, unit.Sp(size), s+suffix)
		if suffix != "" {
			l.Truncator = "…" + suffix
		}
		l.Color = col
		l.MaxLines = 1
		if bold {
			l.Font.Weight = font.SemiBold
		}
		layout.Center.Layout(g, func(g C) layout.Dimensions { g.Constraints.Min.X = g.Constraints.Max.X; return l.Layout(g) })
	})
}

func progress(g C, start time.Time, ms int) float64 {
	p := min(1, max(0, float64(g.Now.Sub(start))/float64(time.Duration(ms)*time.Millisecond)))
	if p < 1 {
		g.Execute(op.InvalidateCmd{})
	}
	return 1 - (1-p)*(1-p)
}
func (v *view) click(g C, id, label string, x, y, w, h int, bg ink, draw func(C)) bool {
	b := v.buttons[id]
	if b == nil {
		b = new(button)
		v.buttons[id] = b
	}
	clicked := b.Clicked(g)
	area(g, x, y, w, h, func(g C) {
		b.Layout(g, func(g C) layout.Dimensions {
			semantic.LabelOp(label).Add(g.Ops)
			semantic.Button.Add(g.Ops)
			if g.Enabled() {
				pointer.CursorPointer.Add(g.Ops)
			}
			if b.Hovered() != b.hover {
				b.hover = b.Hovered()
				b.changed = g.Now
			}
			f := progress(g, b.changed, 110)
			if !b.hover {
				f = 1 - f
			}
			if b.Pressed() || g.Focused(&b.Clickable) {
				f = 1.6
			}
			rect(g, 0, 0, w, h, 9, mix(bg, v.fg, .075*f))
			draw(g)
			return layout.Dimensions{Size: g.Constraints.Max}
		})
	})
	return clicked
}
func (v *view) btn(g C, id, label, ic string, x, y, w int, bg, fg ink) bool {
	return v.click(g, id, label, x, y, w, 36, bg, func(g C) {
		if ic != "" {
			symbol(g, (w-19)/2, 8, 19, ic, fg)
			return
		}
		l := material.Label(v.th, 14, label)
		l.Color = fg
		l.Font.Weight = font.SemiBold
		l.MaxLines = 1
		layout.Center.Layout(g, l.Layout)
	})
}
func (v *view) field(g C, x, y, w int, e *widget.Editor, hint string, search bool) {
	e.SingleLine = true
	border := v.line
	if g.Focused(e) {
		border = v.accent
	}
	rect(g, x, y, w, 42, 9, border)
	rect(g, x+1, y+1, w-2, 40, 8, v.bg)
	start := 13
	if search {
		symbol(g, x+13, y+12, 18, "search", v.muted)
		start = 42
	}
	area(g, x+start, y, w-start-10, 42, func(g C) {
		semantic.LabelOp(hint).Add(g.Ops)
		ed := material.Editor(v.th, e, hint)
		ed.TextSize = 14
		ed.Color = v.fg
		ed.HintColor = v.muted
		layout.Center.Layout(g, func(g C) layout.Dimensions { g.Constraints.Min.X = g.Constraints.Max.X; return ed.Layout(g) })
	})
}
func (v *view) dot(g C, x, y int, state string) {
	col := v.gray
	switch state {
	case "Connected":
		col = v.green
	case "Error":
		col = v.danger
	case "Disconnected":
	default:
		col = mix(rgb(0xe59e24), v.side, .3+.28*math.Sin(float64(g.Now.UnixMilli()%1200)*math.Pi/600))
		g.Execute(op.InvalidateCmd{At: g.Now.Add(40 * time.Millisecond)})
	}
	rect(g, x, y, 10, 10, 5, col)
}
