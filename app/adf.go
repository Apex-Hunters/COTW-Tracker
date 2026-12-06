package main

// Lecteur ADF (format de données du moteur Apex) pour les sauvegardes de COTW.

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
	"math"
)

var prims = map[uint32]struct {
	kind byte
	size int
}{
	0x580D0A62: {'b', 1}, 0x0CA2821D: {'B', 1}, 0xD13FCF93: {'h', 2}, 0x86D152BD: {'H', 2},
	0x192FE633: {'i', 4}, 0x075E4E4F: {'I', 4}, 0xAF41354F: {'q', 8}, 0xA139E01F: {'Q', 8},
	0x7515A207: {'f', 4}, 0xC609F663: {'d', 8},
}

const tString = 0x8955583E

type adfMember struct {
	name string
	th   uint32
	off  int
	bit  uint
}

type adfType struct {
	meta, size, eth, elen uint32
	members               []adfMember
}

// ReadSave décompresse (SAVE/COMP + zlib) puis lit l'ADF.
func ReadSave(raw []byte) (map[string]interface{}, error) {
	if len(raw) > 32 && string(raw[:4]) == "SAVE" {
		zr, err := zlib.NewReader(bytes.NewReader(raw[32:]))
		if err != nil {
			return nil, err
		}
		out, err := io.ReadAll(zr)
		if err != nil && len(out) == 0 {
			return nil, err
		}
		raw = out
	}
	i := bytes.Index(raw[:min(len(raw), 128)], []byte(" FDA"))
	if i < 0 {
		return nil, errors.New("pas un fichier ADF")
	}
	return parseADF(raw[i:])
}

func parseADF(b []byte) (res map[string]interface{}, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New("fichier incomplet")
		}
	}()
	le := binary.LittleEndian
	u32 := func(o int) uint32 { return le.Uint32(b[o:]) }
	ic, io_, tc, to := int(u32(8)), int(u32(12)), int(u32(16)), int(u32(20))
	nc, no := int(u32(32)), int(u32(36))
	names := make([]string, nc)
	p := no + nc
	for i := 0; i < nc; i++ {
		l := int(b[no+i])
		names[i] = string(b[p : p+l])
		p += l + 1
	}
	types := map[uint32]*adfType{}
	p = to
	for i := 0; i < tc; i++ {
		t := &adfType{meta: u32(p), size: u32(p + 4), eth: u32(p + 28), elen: u32(p + 32)}
		th := u32(p + 12)
		p += 36
		cnt := int(u32(p))
		p += 4
		switch t.meta {
		case 1:
			for k := 0; k < cnt; k++ {
				off := u32(p + 16)
				t.members = append(t.members, adfMember{names[u32(p)], u32(p + 8), int(off & 0xFFFFFF), uint(off >> 24)})
				p += 32
			}
		case 8:
			p += 12 * cnt
		}
		types[th] = t
	}
	res = map[string]interface{}{}
	for k := 0; k < ic; k++ {
		e := io_ + k*24
		th, off, size := u32(e+4), int(u32(e+8)), int(u32(e+12))
		r := &reader{d: b[off : off+size], types: types}
		res[names[u32(e+16)]] = r.read(0, th, 0)
	}
	return res, nil
}

type reader struct {
	d     []byte
	types map[uint32]*adfType
}

func (r *reader) prim(pos int, th uint32) interface{} {
	le := binary.LittleEndian
	d := r.d[pos:]
	switch prims[th].kind {
	case 'b':
		return float64(int8(d[0]))
	case 'B':
		return float64(d[0])
	case 'h':
		return float64(int16(le.Uint16(d)))
	case 'H':
		return float64(le.Uint16(d))
	case 'i':
		return float64(int32(le.Uint32(d)))
	case 'I':
		return float64(le.Uint32(d))
	case 'q':
		return float64(int64(le.Uint64(d)))
	case 'Q':
		return float64(le.Uint64(d))
	case 'f':
		return float64(math.Float32frombits(le.Uint32(d)))
	case 'd':
		return math.Float64frombits(le.Uint64(d))
	}
	return nil
}

func (r *reader) read(pos int, th uint32, bit uint) interface{} {
	if _, ok := prims[th]; ok {
		return r.prim(pos, th)
	}
	le := binary.LittleEndian
	if th == tString {
		o := int(le.Uint32(r.d[pos:]))
		e := bytes.IndexByte(r.d[o:], 0)
		return string(r.d[o : o+e])
	}
	t := r.types[th]
	if t == nil {
		return nil
	}
	switch t.meta {
	case 1:
		m := make(map[string]interface{}, len(t.members))
		for _, mb := range t.members {
			m[mb.name] = r.read(pos+mb.off, mb.th, mb.bit)
		}
		return m
	case 3, 4:
		var off, n int
		if t.meta == 3 {
			off, n = int(le.Uint32(r.d[pos:])), int(le.Uint32(r.d[pos+8:]))
		} else {
			off, n = pos, int(t.elen)
		}
		if p, ok := prims[t.eth]; ok {
			if n > 4096 {
				return float64(n)
			}
			a := make([]interface{}, n)
			for i := range a {
				a[i] = r.prim(off+i*p.size, t.eth)
			}
			return a
		}
		esz := 8
		if et := r.types[t.eth]; et != nil {
			esz = int(et.size)
		}
		a := make([]interface{}, n)
		for i := range a {
			a[i] = r.read(off+i*esz, t.eth, 0)
		}
		return a
	case 7:
		var v uint64
		for i := int(t.size) - 1; i >= 0; i-- {
			v = v<<8 | uint64(r.d[pos+i])
		}
		return float64((v >> bit) & 1)
	case 8:
		return float64(le.Uint32(r.d[pos:]))
	case 9:
		if t.size == 4 {
			return float64(le.Uint32(r.d[pos:]))
		}
	}
	return nil
}

// Petits utilitaires d'accès
func m(v interface{}) map[string]interface{} {
	if x, ok := v.(map[string]interface{}); ok {
		return x
	}
	return nil
}
func arr(v interface{}) []interface{} {
	if x, ok := v.([]interface{}); ok {
		return x
	}
	return nil
}
func num(v interface{}) float64 {
	if x, ok := v.(float64); ok {
		return x
	}
	return 0
}
func first(d map[string]interface{}) map[string]interface{} {
	for _, v := range d {
		return m(v)
	}
	return nil
}
