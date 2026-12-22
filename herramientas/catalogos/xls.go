package catalogos

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf16"
)

// Lector mínimo de .xls (OLE2 + BIFF8, solo stdlib) para la fuente del
// catálogo 03: UN/ECE solo publica la Rec. 20 Rev. 13 en ese formato. Lee
// únicamente celdas de texto (LABELSST), que es lo que usa esa hoja.

// Registros BIFF8.
const (
	biffEOF      = 0x000A
	biffContinue = 0x003C
	biffHoja     = 0x0085 // BOUNDSHEET
	biffSST      = 0x00FC
	biffLabelSST = 0x00FD
	biffBOF      = 0x0809
)

const finCadena = 0xFFFFFFFE // ENDOFCHAIN

var errXLS = errors.New("xls dañado o no soportado")

// LeerHojaXLS devuelve las filas (columna 0-based → texto) de la hoja nombre.
func LeerHojaXLS(ruta, nombre string) (filas []map[int]string, err error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return nil, err
	}
	defer func() { // un archivo truncado da índices fuera de rango
		if r := recover(); r != nil {
			filas, err = nil, fmt.Errorf("%s: %w: %v", ruta, errXLS, r)
		}
	}()
	libro, err := flujoWorkbook(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ruta, err)
	}
	return leerBIFF(libro, nombre)
}

// flujoWorkbook extrae el flujo "Workbook" del contenedor OLE2.
func flujoWorkbook(b []byte) ([]byte, error) {
	le := binary.LittleEndian
	if len(b) < 512 || le.Uint64(b) != 0xE11AB1A1E011CFD0 {
		return nil, fmt.Errorf("%w: no es OLE2", errXLS)
	}
	tam := 1 << le.Uint16(b[30:])
	sector := func(n uint32) []byte { i := (int(n) + 1) * tam; return b[i:min(i+tam, len(b))] }

	// DIFAT: 109 entradas en la cabecera y, si hacen falta, sectores encadenados.
	var difat []uint32
	for i := range 109 {
		difat = append(difat, le.Uint32(b[76+4*i:]))
	}
	for s, n := le.Uint32(b[68:]), le.Uint32(b[72:]); n > 0; n-- {
		sec := sector(s)
		for i := 0; i < tam-4; i += 4 {
			difat = append(difat, le.Uint32(sec[i:]))
		}
		s = le.Uint32(sec[tam-4:])
	}
	var fat []uint32
	for _, s := range difat[:le.Uint32(b[44:])] {
		sec := sector(s)
		for i := 0; i < tam; i += 4 {
			fat = append(fat, le.Uint32(sec[i:]))
		}
	}
	cadena := func(s uint32) ([]byte, error) {
		var out []byte
		for pasos := 0; s != finCadena; pasos++ {
			if pasos > len(fat) {
				return nil, fmt.Errorf("%w: cadena de sectores en bucle", errXLS)
			}
			out = append(out, sector(s)...)
			s = fat[s]
		}
		return out, nil
	}

	dir, err := cadena(le.Uint32(b[48:]))
	if err != nil {
		return nil, err
	}
	for i := 0; i+128 <= len(dir); i += 128 {
		e := dir[i : i+128]
		n := int(le.Uint16(e[64:]))
		if n < 2 || utf16le(e[:n-2]) != "Workbook" {
			continue
		}
		largo := le.Uint32(e[120:])
		if largo < le.Uint32(b[56:]) {
			return nil, fmt.Errorf("%w: libro en el miniflujo", errXLS)
		}
		f, err := cadena(le.Uint32(e[116:]))
		if err != nil {
			return nil, err
		}
		return f[:largo], nil
	}
	return nil, fmt.Errorf("%w: sin flujo Workbook", errXLS)
}

func leerBIFF(b []byte, nombre string) ([]map[int]string, error) {
	le := binary.LittleEndian
	registro := func(p int) (tipo uint16, datos []byte, sig int) {
		n := int(le.Uint16(b[p+2:]))
		return le.Uint16(b[p:]), b[p+4 : p+4+n], p + 4 + n
	}
	if t, d, _ := registro(0); t != biffBOF || le.Uint16(d) != 0x0600 {
		return nil, fmt.Errorf("%w: no es BIFF8", errXLS)
	}

	// Globales: posición de la hoja y tabla de textos compartidos.
	var textos []string
	inicio := -1
	for p := 0; ; {
		t, d, sig := registro(p)
		if t == biffEOF {
			break
		}
		switch t {
		case biffHoja:
			if n, _ := (&lectorSST{trozos: [][]byte{d[7:]}}).caracteres(int(d[6])); n == nombre {
				inicio = int(le.Uint32(d))
			}
		case biffSST:
			trozos := [][]byte{d}
			for {
				tc, dc, s := registro(sig)
				if tc != biffContinue {
					break
				}
				trozos, sig = append(trozos, dc), s
			}
			var err error
			if textos, err = leerSST(trozos); err != nil {
				return nil, err
			}
		}
		p = sig
	}
	if inicio < 0 {
		return nil, fmt.Errorf("sin hoja %q", nombre)
	}

	var filas []map[int]string
	for p := inicio; ; {
		t, d, sig := registro(p)
		if t == biffEOF {
			return filas, nil
		}
		if t == biffLabelSST {
			f, c := int(le.Uint16(d)), int(le.Uint16(d[2:]))
			for len(filas) <= f {
				filas = append(filas, map[int]string{})
			}
			// Espacios y saltos de línea internos → un solo espacio.
			if v := strings.Join(strings.Fields(textos[le.Uint32(d[6:])]), " "); v != "" {
				filas[f][c] = v
			}
		}
		p = sig
	}
}

// lectorSST recorre la SST repartida en registros CONTINUE.
type lectorSST struct {
	trozos [][]byte
	pos    int
}

func (l *lectorSST) saltarVacios() {
	for len(l.trozos) > 1 && l.pos >= len(l.trozos[0]) {
		l.trozos, l.pos = l.trozos[1:], 0
	}
}

func (l *lectorSST) bytes(n int) []byte {
	out := make([]byte, 0, n)
	for len(out) < n {
		l.saltarVacios()
		k := min(n-len(out), len(l.trozos[0])-l.pos)
		if k == 0 {
			panic("texto compartido truncado")
		}
		out = append(out, l.trozos[0][l.pos:l.pos+k]...)
		l.pos += k
	}
	return out
}

// caracteres lee el byte de opciones y n caracteres. Si el texto se corta en
// un CONTINUE, el trozo siguiente empieza con otro byte de opciones.
func (l *lectorSST) caracteres(n int) (texto string, opciones byte) {
	opciones = l.bytes(1)[0]
	return l.cuerpo(n, opciones), opciones
}

func (l *lectorSST) cuerpo(n int, op byte) string {
	var u []uint16
	for len(u) < n {
		if l.pos >= len(l.trozos[0]) {
			l.saltarVacios()
			op = l.bytes(1)[0]
		}
		if op&1 != 0 {
			u = append(u, binary.LittleEndian.Uint16(l.bytes(2)))
		} else {
			u = append(u, uint16(l.bytes(1)[0]))
		}
	}
	return string(utf16.Decode(u))
}

func leerSST(trozos [][]byte) ([]string, error) {
	le := binary.LittleEndian
	l := &lectorSST{trozos: trozos}
	total := int(le.Uint32(l.bytes(8)[4:]))
	out := make([]string, 0, total)
	for range total {
		n := int(le.Uint16(l.bytes(2)))
		op := l.bytes(1)[0]
		formatos, extra := 0, 0
		if op&0x08 != 0 {
			formatos = int(le.Uint16(l.bytes(2)))
		}
		if op&0x04 != 0 {
			extra = int(le.Uint32(l.bytes(4)))
		}
		out = append(out, l.cuerpo(n, op))
		l.bytes(4*formatos + extra)
	}
	return out, nil
}

func utf16le(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}
