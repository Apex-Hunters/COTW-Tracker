package main

// Petit générateur de QR code (mode octet, correction M, versions 1 à 10), d'après l'algorithme
// de référence de Project Nayuki (MIT). Sert au lien de la page mobile.

import (
	"errors"
	"fmt"
	"strings"
)

var (
	qrEccM    = [11]int{-1, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26} // codes de correction par bloc
	qrBlocksM = [11]int{-1, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5}           // nombre de blocs
)

type qrCode struct {
	size int
	mod  [][]bool
	fn   [][]bool // module réservé (motifs fixes)
}

func qrRawModules(ver int) int {
	r := (16*ver+128)*ver + 64
	if ver >= 2 {
		n := ver/7 + 2
		r -= (25*n-10)*n - 55
		if ver >= 7 {
			r -= 36
		}
	}
	return r
}

func qrDataCodewords(ver int) int {
	return qrRawModules(ver)/8 - qrEccM[ver]*qrBlocksM[ver]
}

// qrEncode fabrique le QR code du texte (mode octet).
func qrEncode(text string) (*qrCode, error) {
	data := []byte(text)
	ver := 0
	for v := 1; v <= 10; v++ {
		cc := 8
		if v >= 10 {
			cc = 16
		}
		if 4+cc+len(data)*8 <= qrDataCodewords(v)*8 {
			ver = v
			break
		}
	}
	if ver == 0 {
		return nil, errors.New("texte trop long")
	}
	// bits : mode octet, longueur, données, terminaison, remplissage
	var bits []bool
	put := func(val, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, (val>>uint(i))&1 != 0)
		}
	}
	put(4, 4)
	if ver >= 10 {
		put(len(data), 16)
	} else {
		put(len(data), 8)
	}
	for _, b := range data {
		put(int(b), 8)
	}
	capBits := qrDataCodewords(ver) * 8
	t := capBits - len(bits)
	if t > 4 {
		t = 4
	}
	put(0, t)
	put(0, (8-len(bits)%8)%8)
	for pad := 0xEC; len(bits) < capBits; pad ^= 0xEC ^ 0x11 {
		put(pad, 8)
	}
	cw := make([]byte, len(bits)/8)
	for i, b := range bits {
		if b {
			cw[i>>3] |= 1 << uint(7-i&7)
		}
	}
	all := qrInterleave(cw, ver)

	q := &qrCode{size: ver*4 + 17}
	q.mod = make([][]bool, q.size)
	q.fn = make([][]bool, q.size)
	for i := range q.mod {
		q.mod[i] = make([]bool, q.size)
		q.fn[i] = make([]bool, q.size)
	}
	q.drawFunction(ver)
	q.drawData(all)
	best, bestP := 0, int(^uint(0)>>1)
	for m := 0; m < 8; m++ {
		q.applyMask(m)
		q.drawFormat(m)
		if p := q.penalty(); p < bestP {
			best, bestP = m, p
		}
		q.applyMask(m)
	}
	q.applyMask(best)
	q.drawFormat(best)
	return q, nil
}

func qrInterleave(data []byte, ver int) []byte {
	nb, ecl := qrBlocksM[ver], qrEccM[ver]
	raw := qrRawModules(ver) / 8
	short := nb - raw%nb
	shortLen := raw / nb
	div := qrRSDivisor(ecl)
	var blocks [][]byte
	k := 0
	for i := 0; i < nb; i++ {
		n := shortLen - ecl
		if i >= short {
			n++
		}
		d := append([]byte{}, data[k:k+n]...)
		k += n
		ecc := qrRSRemainder(d, div)
		if i < short {
			d = append(d, 0)
		}
		blocks = append(blocks, append(d, ecc...))
	}
	var out []byte
	for i := 0; i < len(blocks[0]); i++ {
		for j, b := range blocks {
			if i != shortLen-ecl || j >= short {
				out = append(out, b[i])
			}
		}
	}
	return out
}

func qrMul(x, y byte) byte {
	z := 0
	for i := 7; i >= 0; i-- {
		z = (z << 1) ^ ((z >> 7) * 0x11D)
		z ^= int((y>>uint(i))&1) * int(x)
	}
	return byte(z)
}

func qrRSDivisor(deg int) []byte {
	r := make([]byte, deg)
	r[deg-1] = 1
	root := byte(1)
	for i := 0; i < deg; i++ {
		for j := range r {
			r[j] = qrMul(r[j], root)
			if j+1 < len(r) {
				r[j] ^= r[j+1]
			}
		}
		root = qrMul(root, 2)
	}
	return r
}

func qrRSRemainder(data, div []byte) []byte {
	r := make([]byte, len(div))
	for _, b := range data {
		f := b ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i := range r {
			r[i] ^= qrMul(div[i], f)
		}
	}
	return r
}

func (q *qrCode) set(x, y int, dark bool) { q.mod[y][x] = dark; q.fn[y][x] = true }

func (q *qrCode) drawFunction(ver int) {
	for i := 0; i < q.size; i++ {
		q.set(6, i, i%2 == 0)
		q.set(i, 6, i%2 == 0)
	}
	finder := func(x, y int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				d := max(abs(dx), abs(dy))
				xx, yy := x+dx, y+dy
				if xx >= 0 && xx < q.size && yy >= 0 && yy < q.size {
					q.set(xx, yy, d != 2 && d != 4)
				}
			}
		}
	}
	finder(3, 3)
	finder(q.size-4, 3)
	finder(3, q.size-4)
	if ver >= 2 {
		n := ver/7 + 2
		step := (ver*8 + n*3 + 5) / (n*4 - 4) * 2
		pos := []int{6}
		for p := q.size - 7; len(pos) < n; p -= step {
			pos = append(pos[:1], append([]int{p}, pos[1:]...)...)
		}
		for i, a := range pos {
			for j, b := range pos {
				if (i == 0 && j == 0) || (i == 0 && j == n-1) || (i == n-1 && j == 0) {
					continue
				}
				for dy := -2; dy <= 2; dy++ {
					for dx := -2; dx <= 2; dx++ {
						m := max(abs(dx), abs(dy))
						q.set(a+dx, b+dy, m != 1)
					}
				}
			}
		}
	}
	q.drawFormat(0) // réserve les zones de format
	if ver >= 7 {
		rem := ver
		for i := 0; i < 12; i++ {
			rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
		}
		bits := ver<<12 | rem
		for i := 0; i < 18; i++ {
			b := (bits>>uint(i))&1 != 0
			a, c := q.size-11+i%3, i/3
			q.set(a, c, b)
			q.set(c, a, b)
		}
	}
}

func (q *qrCode) drawFormat(mask int) {
	data := 0<<3 | mask // correction M = 00
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := (data<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return (bits>>uint(i))&1 != 0 }
	for i := 0; i <= 5; i++ {
		q.set(8, i, bit(i))
	}
	q.set(8, 7, bit(6))
	q.set(8, 8, bit(7))
	q.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		q.set(14-i, 8, bit(i))
	}
	for i := 0; i < 8; i++ {
		q.set(q.size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		q.set(8, q.size-15+i, bit(i))
	}
	q.set(8, q.size-8, true)
}

func (q *qrCode) drawData(data []byte) {
	i := 0
	for right := q.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := 0; vert < q.size; vert++ {
			for j := 0; j < 2; j++ {
				x := right - j
				up := (right+1)&2 == 0
				y := vert
				if up {
					y = q.size - 1 - vert
				}
				if !q.fn[y][x] && i < len(data)*8 {
					q.mod[y][x] = (data[i>>3]>>uint(7-i&7))&1 != 0
					i++
				}
			}
		}
	}
}

func (q *qrCode) applyMask(m int) {
	for y := 0; y < q.size; y++ {
		for x := 0; x < q.size; x++ {
			var inv bool
			switch m {
			case 0:
				inv = (x+y)%2 == 0
			case 1:
				inv = y%2 == 0
			case 2:
				inv = x%3 == 0
			case 3:
				inv = (x+y)%3 == 0
			case 4:
				inv = (x/3+y/2)%2 == 0
			case 5:
				inv = x*y%2+x*y%3 == 0
			case 6:
				inv = (x*y%2+x*y%3)%2 == 0
			case 7:
				inv = ((x+y)%2+x*y%3)%2 == 0
			}
			if inv && !q.fn[y][x] {
				q.mod[y][x] = !q.mod[y][x]
			}
		}
	}
}

// penalty : règles de pénalité de la norme (suites, blocs 2×2, motifs de type viseur, équilibre).
func (q *qrCode) penalty() int {
	p, n := 0, q.size
	line := func(get func(i int) bool) {
		run, prev := 0, false
		var hist []int
		for i := 0; i < n; i++ {
			c := get(i)
			if i == 0 || c != prev {
				if i > 0 {
					hist = append(hist, run)
				}
				run, prev = 1, c
			} else {
				run++
			}
			if run == 5 {
				p += 3
			} else if run > 5 {
				p++
			}
		}
		hist = append(hist, run)
		// motif 1:1:3:1:1 entouré de clair (approximation des runs)
		first := get(0)
		for k := 0; k+4 < len(hist); k++ {
			dark := (k%2 == 0) == first
			if !dark {
				continue
			}
			u := hist[k+1]
			if hist[k] == u && hist[k+2] == 3*u && hist[k+3] == u && hist[k+4] == u {
				before := k == 0 || hist[k-1] >= 4*u
				after := k+5 >= len(hist) || hist[k+5] >= 4*u
				if before || after {
					p += 40
				}
			}
		}
	}
	for y := 0; y < n; y++ {
		line(func(i int) bool { return q.mod[y][i] })
	}
	for x := 0; x < n; x++ {
		line(func(i int) bool { return q.mod[i][x] })
	}
	dark := 0
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if q.mod[y][x] {
				dark++
			}
			if x < n-1 && y < n-1 {
				c := q.mod[y][x]
				if c == q.mod[y][x+1] && c == q.mod[y+1][x] && c == q.mod[y+1][x+1] {
					p += 3
				}
			}
		}
	}
	total := n * n
	k := (abs(dark*20-total*10)+total-1)/total - 1
	if k > 0 {
		p += k * 10
	}
	return p
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// svg : le QR code en SVG (marge de 4 modules).
func (q *qrCode) svg() string {
	var b strings.Builder
	s := q.size + 8
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="100%%" height="100%%" fill="#fff"/><path fill="#000" d="`, s, s)
	for y := 0; y < q.size; y++ {
		for x := 0; x < q.size; x++ {
			if q.mod[y][x] {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+4, y+4)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}
