// Package catalogos convierte y verifica los catálogos de referencia
// versionados en contratos/catalogos/ (03-organizacion ORG-R7, P-ORG-04).
package catalogos

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// LeerPrimeraHoja devuelve las filas de la primera hoja de un .xlsx (solo
// stdlib: archive/zip + encoding/xml). Cada fila es un mapa columna → texto
// ("A" → "010101"); las celdas vacías no aparecen.
func LeerPrimeraHoja(ruta string) ([]map[string]string, error) {
	z, err := zip.OpenReader(ruta)
	if err != nil {
		return nil, fmt.Errorf("abrir %s: %w", ruta, err)
	}
	defer func() { _ = z.Close() }()

	archivos := map[string]*zip.File{}
	for _, f := range z.File {
		archivos[f.Name] = f
	}
	var compartidas []string
	if f, ok := archivos["xl/sharedStrings.xml"]; ok {
		if compartidas, err = leerCompartidas(f); err != nil {
			return nil, err
		}
	}
	hoja, ok := archivos["xl/worksheets/sheet1.xml"]
	if !ok {
		return nil, fmt.Errorf("%s: no tiene xl/worksheets/sheet1.xml", ruta)
	}
	return leerHoja(hoja, compartidas)
}

func abrirXML(f *zip.File, v any) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	return xml.NewDecoder(io.LimitReader(rc, 64<<20)).Decode(v)
}

type texto struct {
	T string  `xml:"t"`
	R []texto `xml:"r"`
}

func (t texto) String() string {
	var b strings.Builder
	b.WriteString(t.T)
	for _, r := range t.R {
		b.WriteString(r.T)
	}
	return b.String()
}

func leerCompartidas(f *zip.File) ([]string, error) {
	var sst struct {
		SI []texto `xml:"si"`
	}
	if err := abrirXML(f, &sst); err != nil {
		return nil, fmt.Errorf("sharedStrings: %w", err)
	}
	out := make([]string, len(sst.SI))
	for i, si := range sst.SI {
		out[i] = si.String()
	}
	return out, nil
}

func leerHoja(f *zip.File, compartidas []string) ([]map[string]string, error) {
	var ws struct {
		Filas []struct {
			Celdas []struct {
				Ref    string `xml:"r,attr"`
				Tipo   string `xml:"t,attr"`
				Valor  string `xml:"v"`
				Inline texto  `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := abrirXML(f, &ws); err != nil {
		return nil, fmt.Errorf("hoja: %w", err)
	}
	filas := make([]map[string]string, 0, len(ws.Filas))
	for _, r := range ws.Filas {
		fila := map[string]string{}
		for _, c := range r.Celdas {
			v := c.Valor
			switch c.Tipo {
			case "s":
				i, err := strconv.Atoi(v)
				if err != nil || i < 0 || i >= len(compartidas) {
					return nil, fmt.Errorf("celda %s: índice de texto compartido inválido %q", c.Ref, v)
				}
				v = compartidas[i]
			case "inlineStr":
				v = c.Inline.String()
			}
			if v = strings.TrimSpace(v); v != "" {
				fila[strings.TrimRight(c.Ref, "0123456789")] = v
			}
		}
		filas = append(filas, fila)
	}
	return filas, nil
}
