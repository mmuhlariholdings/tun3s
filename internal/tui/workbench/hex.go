package workbench

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// hexContext is how many rows of neighbouring bytes the hex view shows
// before and after the parameter.
const hexContext = 4

// hexView shows a parameter's bytes in the ROM with their neighbours (SPEC §6,
// Hex). The parameter's bytes are bright, bytes that differ from stock amber
// and underlined; everything else is dim.
type hexView struct {
	p          *Param
	rom, stock []byte
	off        int // first visible row
	visRows    int // set while drawing
	perRow     int // bytes per row, set while drawing
	pendingG   bool
}

func newHexView(p *Param, rom, stock []byte) *hexView {
	return &hexView{p: p, rom: rom, stock: stock, perRow: 16}
}

// span is the byte range shown: the parameter's rows plus context, aligned
// to whole rows and clamped to the ROM.
func (h *hexView) span() (start, end int) {
	n := h.perRow
	start = int(h.p.Start)/n*n - hexContext*n
	end = (int(h.p.End)+n-1)/n*n + hexContext*n
	return max(0, start), min(len(h.rom), end)
}

func (h *hexView) rows() int {
	start, end := h.span()
	return (end - start + h.perRow - 1) / h.perRow
}

func (h *hexView) inParam(a int) bool {
	for _, r := range h.p.Ranges {
		if int64(a) >= r[0] && int64(a) < r[1] {
			return true
		}
	}
	return false
}

// size is the number of bytes the parameter occupies.
func (h *hexView) size() int {
	n := 0
	for a := int(h.p.Start); a < int(h.p.End); a++ {
		if h.inParam(a) {
			n++
		}
	}
	return n
}

func (h *hexView) changed(a int) bool {
	return h.stock != nil && a < len(h.stock) && h.rom[a] != h.stock[a]
}

// changedBytes counts the parameter's bytes that differ from stock.
func (h *hexView) changedBytes() int {
	n := 0
	for a := int(h.p.Start); a < int(h.p.End) && a < len(h.rom); a++ {
		if h.inParam(a) && h.changed(a) {
			n++
		}
	}
	return n
}

func (h *hexView) handleKey(ev *tcell.EventKey) bool {
	g := h.pendingG
	h.pendingG = false
	page := max(1, h.visRows-1)
	switch ev.Key() {
	case tcell.KeyUp:
		h.off--
	case tcell.KeyDown:
		h.off++
	case tcell.KeyPgUp, tcell.KeyCtrlU:
		h.off -= page
	case tcell.KeyPgDn, tcell.KeyCtrlD:
		h.off += page
	case tcell.KeyHome:
		h.off = 0
	case tcell.KeyEnd:
		h.off = h.rows()
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'k':
			h.off--
		case 'j':
			h.off++
		case 'G':
			h.off = h.rows()
		case 'g':
			if g {
				h.off = 0
			} else {
				h.pendingG = true
			}
		default:
			return false
		}
	default:
		return false
	}
	h.clampOff()
	return true
}

func (h *hexView) clampOff() { h.off = clamp(h.off, 0, max(0, h.rows()-h.visRows)) }

func (h *hexView) draw(screen tcell.Screen, r rect) {
	if r.w < 30 || r.h < 4 {
		return
	}
	// 10 for the address, 3 per byte, a gap of 2 and 1 per byte of text.
	h.perRow = 16
	if 12+h.perRow*4 > r.w {
		h.perRow = 8
	}
	start, end := h.span()
	summary := fmt.Sprintf("0x%06X–0x%06X · %s", h.p.Start, h.p.End, plural(h.size(), "byte"))
	if h.stock != nil {
		summary += fmt.Sprintf(" · %d changed from stock", h.changedBytes())
	}
	putStr(screen, r.x, r.y, r.w, summary, fg(colDim), tview.AlignLeft)

	head := "offset   "
	for i := range h.perRow {
		head += fmt.Sprintf(" %02X", i)
	}
	putStr(screen, r.x, r.y+2, r.w, head, fg(colQuiet), tview.AlignLeft)

	h.visRows = max(1, r.h-3)
	h.clampOff()
	for i := range h.visRows {
		row := h.off + i
		a0 := start + row*h.perRow
		if a0 >= end {
			break
		}
		y := r.y + 3 + i
		addrSt := fg(colDim)
		if h.inParam(a0) || h.inParam(min(end, a0+h.perRow)-1) {
			addrSt = fg(colInfo)
		}
		x := text(screen, r.x, y, fmt.Sprintf("0x%06X ", a0), addrSt)
		tx := x + 1 + h.perRow*3 + 1
		for j := range h.perRow {
			a := a0 + j
			if a >= end {
				break
			}
			st := fg(colQuiet)
			if h.inParam(a) {
				st = fg(colText).Bold(true)
			}
			if h.changed(a) {
				st = fg(colAccent).Bold(true).Underline(true)
			}
			text(screen, x+1+j*3, y, fmt.Sprintf("%02X", h.rom[a]), st)
			c := rune(h.rom[a])
			if c < 0x20 || c > 0x7e {
				c = '.'
			}
			screen.SetContent(tx+j, y, c, nil, st)
		}
	}
	if h.off+h.visRows < h.rows() {
		text(screen, r.x+r.w-1, r.y+2+h.visRows, "⌄", fg(colDim))
	}
}
