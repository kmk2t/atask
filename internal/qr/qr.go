// Package qr makes QR codes (byte mode, error correction level M, versions
// 1 to 10) and draws them for a terminal. It covers what atask web --lan
// needs (a URL of about 60 bytes) without a dependency.
package qr

import (
	"errors"
	"strings"
)

// MaxBytes is the most a code can carry (version 10, level M).
const MaxBytes = 213

// Code is a QR code: Modules[y][x] is true for a dark module.
type Code struct {
	Version int
	Mask    int
	Modules [][]bool
}

func (c *Code) Size() int { return len(c.Modules) }

type block struct{ ecPerBlock, n1, data1, n2, data2 int }

// Level M, versions 1 to 10 (ISO/IEC 18004 table 9).
var blocks = [...]block{
	{}, {10, 1, 16, 0, 0}, {16, 1, 28, 0, 0}, {26, 1, 44, 0, 0}, {18, 2, 32, 0, 0}, {24, 2, 43, 0, 0},
	{16, 4, 27, 0, 0}, {18, 4, 31, 0, 0}, {22, 2, 38, 2, 39}, {22, 3, 36, 2, 37}, {26, 4, 43, 1, 44},
}

var alignment = [...][]int{
	{}, {}, {6, 18}, {6, 22}, {6, 26}, {6, 30}, {6, 34}, {6, 22, 38}, {6, 24, 42}, {6, 26, 46}, {6, 28, 50},
}

func (b block) dataLen() int { return b.n1*b.data1 + b.n2*b.data2 }

// Encode makes the smallest code that holds data, with the mask of the
// lowest penalty.
func Encode(data []byte) (*Code, error) {
	ver := 0
	for v := 1; v < len(blocks); v++ {
		count := 8
		if v >= 10 {
			count = 16
		}
		if 4+count+8*len(data) <= 8*blocks[v].dataLen() {
			ver = v
			break
		}
	}
	if ver == 0 {
		return nil, errors.New("qr: too long")
	}
	words := codewords(ver, data)
	var best *Code
	bestScore := 0
	for mask := 0; mask < 8; mask++ {
		c := build(ver, mask, words)
		if s := c.penalty(); best == nil || s < bestScore {
			best, bestScore = c, s
		}
	}
	return best, nil
}

type bits struct{ b []byte }

func (w *bits) put(v, n int) {
	for i := n - 1; i >= 0; i-- {
		w.b = append(w.b, byte(v>>i&1))
	}
}

func codewords(ver int, data []byte) []byte {
	bl := blocks[ver]
	capBits := 8 * bl.dataLen()
	var w bits
	w.put(0b0100, 4)
	if ver >= 10 {
		w.put(len(data), 16)
	} else {
		w.put(len(data), 8)
	}
	for _, d := range data {
		w.put(int(d), 8)
	}
	w.put(0, min(4, capBits-len(w.b)))
	w.put(0, (8-len(w.b)%8)%8)
	for pad := 0xEC; len(w.b) < capBits; pad ^= 0xEC ^ 0x11 {
		w.put(pad, 8)
	}
	all := make([]byte, len(w.b)/8)
	for i, bit := range w.b {
		all[i/8] |= bit << (7 - i%8)
	}

	div := rsDivisor(bl.ecPerBlock)
	var dataBlocks, ecBlocks [][]byte
	for i := 0; i < bl.n1+bl.n2; i++ {
		n := bl.data1
		if i >= bl.n1 {
			n = bl.data2
		}
		d := all[:n]
		all = all[n:]
		dataBlocks = append(dataBlocks, d)
		ecBlocks = append(ecBlocks, rsRemainder(d, div))
	}
	var out []byte
	for i := 0; i < max(bl.data1, bl.data2); i++ {
		for _, d := range dataBlocks {
			if i < len(d) {
				out = append(out, d[i])
			}
		}
	}
	for i := 0; i < bl.ecPerBlock; i++ {
		for _, e := range ecBlocks {
			out = append(out, e[i])
		}
	}
	return out
}

func gfMul(x, y byte) byte {
	var z byte
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ (z>>7)*0x1D
		z ^= (y >> i & 1) * x
	}
	return z
}

func rsDivisor(degree int) []byte {
	d := make([]byte, degree)
	d[degree-1] = 1
	var root byte = 1
	for i := 0; i < degree; i++ {
		for j := range d {
			d[j] = gfMul(d[j], root)
			if j+1 < len(d) {
				d[j] ^= d[j+1]
			}
		}
		root = gfMul(root, 2)
	}
	return d
}

func rsRemainder(data, div []byte) []byte {
	r := make([]byte, len(div))
	for _, b := range data {
		f := b ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i := range r {
			r[i] ^= gfMul(div[i], f)
		}
	}
	return r
}

type grid struct {
	size     int
	dark     [][]bool
	function [][]bool
}

func (g *grid) set(x, y int, dark bool) {
	g.dark[y][x] = dark
	g.function[y][x] = true
}

func build(ver, mask int, words []byte) *Code {
	size := 17 + 4*ver
	g := &grid{size: size}
	for range size {
		g.dark = append(g.dark, make([]bool, size))
		g.function = append(g.function, make([]bool, size))
	}
	for i := range size {
		g.set(6, i, i%2 == 0)
		g.set(i, 6, i%2 == 0)
	}
	for _, p := range [][2]int{{3, 3}, {size - 4, 3}, {3, size - 4}} {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := p[0]+dx, p[1]+dy
				if x >= 0 && x < size && y >= 0 && y < size {
					d := max(abs(dx), abs(dy))
					g.set(x, y, d != 2 && d != 4)
				}
			}
		}
	}
	pos := alignment[ver]
	for i, ax := range pos {
		for j, ay := range pos {
			if i == 0 && j == 0 || i == 0 && j == len(pos)-1 || i == len(pos)-1 && j == 0 {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					g.set(ax+dx, ay+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	g.format(mask)
	if ver >= 7 {
		rem := ver
		for range 12 {
			rem = rem<<1 ^ (rem>>11)*0x1F25
		}
		v := ver<<12 | rem
		for i := range 18 {
			bit := v>>i&1 != 0
			a, b := size-11+i%3, i/3
			g.set(a, b, bit)
			g.set(b, a, bit)
		}
	}

	i := 0
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := range size {
			for j := range 2 {
				x := right - j
				y := vert
				if (right+1)&2 == 0 {
					y = size - 1 - vert
				}
				if g.function[y][x] {
					continue
				}
				if i < len(words)*8 {
					g.dark[y][x] = words[i/8]>>(7-i%8)&1 != 0
					i++
				}
				if masked(mask, x, y) {
					g.dark[y][x] = !g.dark[y][x]
				}
			}
		}
	}
	return &Code{Version: ver, Mask: mask, Modules: g.dark}
}

// format draws both copies of the format information (level M = 00).
func (g *grid) format(mask int) {
	data := 0b00<<3 | mask
	rem := data
	for range 10 {
		rem = rem<<1 ^ (rem>>9)*0x537
	}
	f := (data<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return f>>i&1 != 0 }
	for i := 0; i <= 5; i++ {
		g.set(8, i, bit(i))
	}
	g.set(8, 7, bit(6))
	g.set(8, 8, bit(7))
	g.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		g.set(14-i, 8, bit(i))
	}
	for i := 0; i < 8; i++ {
		g.set(g.size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		g.set(8, g.size-15+i, bit(i))
	}
	g.set(8, g.size-8, true)
}

func masked(mask, x, y int) bool {
	switch mask {
	case 0:
		return (x+y)%2 == 0
	case 1:
		return y%2 == 0
	case 2:
		return x%3 == 0
	case 3:
		return (x+y)%3 == 0
	case 4:
		return (x/3+y/2)%2 == 0
	case 5:
		return x*y%2+x*y%3 == 0
	case 6:
		return (x*y%2+x*y%3)%2 == 0
	default:
		return ((x+y)%2+x*y%3)%2 == 0
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// penalty scores a code by the four rules of ISO/IEC 18004 7.8.3.
func (c *Code) penalty() int {
	m, n := c.Modules, c.Size()
	at := func(x, y int, vertical bool) bool {
		if vertical {
			return m[x][y]
		}
		return m[y][x]
	}
	score := 0
	for _, vertical := range []bool{false, true} {
		for y := range n {
			run := 1
			for x := 1; x <= n; x++ {
				if x < n && at(x, y, vertical) == at(x-1, y, vertical) {
					run++
					continue
				}
				if run >= 5 {
					score += 3 + run - 5
				}
				run = 1
			}
			for x := 0; x+7 <= n; x++ {
				if !(at(x, y, vertical) && !at(x+1, y, vertical) && at(x+2, y, vertical) && at(x+3, y, vertical) &&
					at(x+4, y, vertical) && !at(x+5, y, vertical) && at(x+6, y, vertical)) {
					continue
				}
				light := func(from, to int) bool {
					for i := from; i < to; i++ {
						if i >= 0 && i < n && at(i, y, vertical) {
							return false
						}
					}
					return true
				}
				if light(x-4, x) || light(x+7, x+11) {
					score += 40
				}
			}
		}
	}
	dark := 0
	for y := range n {
		for x := range n {
			if m[y][x] {
				dark++
			}
			if x+1 < n && y+1 < n && m[y][x] == m[y][x+1] && m[y][x] == m[y+1][x] && m[y][x] == m[y+1][x+1] {
				score += 3
			}
		}
	}
	total := n * n
	score += ((abs(dark*20-total*10)+total-1)/total - 1) * 10
	return score
}

// Terminal draws the code with half blocks, two rows of modules to a line,
// dark on a white background (ANSI colours, so it reads the same on light and
// dark terminals), with a quiet zone of quiet modules around it.
func (c *Code) Terminal(quiet int) string {
	n := c.Size()
	at := func(x, y int) bool {
		x, y = x-quiet, y-quiet
		return x >= 0 && y >= 0 && x < n && y < n && c.Modules[y][x]
	}
	total := n + 2*quiet
	var b strings.Builder
	for y := 0; y < total; y += 2 {
		b.WriteString("\x1b[30;107m")
		for x := range total {
			top, bottom := at(x, y), y+1 < total && at(x, y+1)
			switch {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		b.WriteString("\x1b[0m\n")
	}
	return b.String()
}
