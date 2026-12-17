package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"html"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

func zipAdd(zw *zip.Writer, name, data string) error {
	f, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = f.Write([]byte(data))
	return err
}

func xlsxWriteStaticFiles(zw *zip.Writer) error {
	files := map[string]string{
		"_rels/.rels":   `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/styles.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="2"><font><sz val="11"/><name val="Tahoma"/></font><font><b/><sz val="11"/><name val="Tahoma"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0"/></cellXfs></styleSheet>`,
	}
	for name, data := range files {
		if err := zipAdd(zw, name, data); err != nil {
			return err
		}
	}
	return nil
}

func buildWorkbookXML(sheets []string) string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>` + strings.Join(sheets, "") + `</sheets></workbook>`
}

func buildWorkbookRelsXML(rels []string) string {
	rels = append(rels, `<Relationship Id="rIdStyles" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`)
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + strings.Join(rels, "") + `</Relationships>`
}

func buildContentTypesXML(overrides []string) string {
	base := `<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` + base + strings.Join(overrides, "") + `</Types>`
}

func buildSheetXML(cols []string, data [][]string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView rightToLeft="1" workbookViewId="0"/></sheetViews><sheetData>`)
	b.WriteString(`<row r="1">`)
	for i, c := range cols {
		b.WriteString(cellXML(1, i+1, c, true))
	}
	b.WriteString(`</row>`)
	for r, row := range data {
		rowNo := r + 2
		b.WriteString(fmt.Sprintf(`<row r="%d">`, rowNo))
		for c := range cols {
			v := ""
			if c < len(row) {
				v = row[c]
			}
			b.WriteString(cellXML(rowNo, c+1, v, false))
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData></worksheet>`)
	return b.String()
}

func cellXML(row, col int, value string, header bool) string {
	style := ""
	if header {
		style = ` s="1"`
	}
	ref := colName(col) + strconv.Itoa(row)
	return fmt.Sprintf(`<c r="%s" t="inlineStr"%s><is><t>%s</t></is></c>`, ref, style, xmlEsc(value))
}

func colName(n int) string {
	out := ""
	for n > 0 {
		n--
		out = string(rune('A'+(n%26))) + out
		n /= 26
	}
	return out
}

func sheetName(name string) string {
	repl := strings.NewReplacer("[", "_", "]", "_", "*", "_", "?", "_", "/", "_", "\\", "_", ":", "_")
	name = repl.Replace(name)
	if len([]rune(name)) > 31 {
		r := []rune(name)
		name = string(r[:31])
	}
	if strings.TrimSpace(name) == "" {
		return "Sheet"
	}
	return name
}

func xmlEsc(s string) string {
	return html.EscapeString(s)
}

func parseXLSX(content []byte) (map[string][][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, err
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	workbook, err := readZipText(files["xl/workbook.xml"])
	if err != nil {
		return nil, err
	}
	relsText, err := readZipText(files["xl/_rels/workbook.xml.rels"])
	if err != nil {
		return nil, err
	}
	rels := parseWorkbookRels(relsText)
	sheets := parseWorkbookSheets(workbook)
	sharedStrings := []string{}
	if sharedText, err := readZipText(files["xl/sharedStrings.xml"]); err == nil {
		sharedStrings = parseSharedStrings(sharedText)
	}
	out := map[string][][]string{}
	for _, sh := range sheets {
		target := rels[sh.relID]
		if target == "" {
			continue
		}
		path := "xl/" + strings.TrimPrefix(target, "/")
		if !strings.HasPrefix(target, "worksheets/") && strings.HasPrefix(target, "xl/") {
			path = target
		}
		if strings.HasPrefix(target, "worksheets/") {
			path = "xl/" + target
		}
		txt, err := readZipText(files[path])
		if err != nil {
			continue
		}
		out[sh.name] = parseSheetRows(txt, sharedStrings)
	}
	return out, nil
}

type workbookSheet struct {
	name  string
	relID string
}

func readZipText(f *zip.File) (string, error) {
	if f == nil {
		return "", os.ErrNotExist
	}
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	return string(b), err
}

func parseWorkbookRels(text string) map[string]string {
	out := map[string]string{}
	re := regexp.MustCompile(`<Relationship[^>]*Id="([^"]+)"[^>]*Target="([^"]+)"`)
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out[m[1]] = html.UnescapeString(m[2])
	}
	return out
}

func parseWorkbookSheets(text string) []workbookSheet {
	out := []workbookSheet{}
	re := regexp.MustCompile(`<sheet[^>]*name="([^"]+)"[^>]*r:id="([^"]+)"`)
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out = append(out, workbookSheet{name: html.UnescapeString(m[1]), relID: m[2]})
	}
	return out
}

func parseSharedStrings(text string) []string {
	out := []string{}
	siRe := regexp.MustCompile(`(?s)<si[^>]*>(.*?)</si>`)
	tRe := regexp.MustCompile(`(?s)<t[^>]*>(.*?)</t>`)
	for _, sm := range siRe.FindAllStringSubmatch(text, -1) {
		parts := []string{}
		for _, tm := range tRe.FindAllStringSubmatch(sm[1], -1) {
			parts = append(parts, html.UnescapeString(stripXML(tm[1])))
		}
		out = append(out, strings.Join(parts, ""))
	}
	return out
}

func parseSheetRows(text string, sharedStrings []string) [][]string {
	rows := [][]string{}
	rowRe := regexp.MustCompile(`(?s)<row[^>]*>(.*?)</row>`)
	cellRe := regexp.MustCompile(`(?s)<c([^>]*)>(.*?)</c>`)
	refRe := regexp.MustCompile(`r="([A-Z]+)\d+"`)
	typeRe := regexp.MustCompile(`t="([^"]+)"`)
	textRe := regexp.MustCompile(`(?s)<t[^>]*>(.*?)</t>`)
	vRe := regexp.MustCompile(`(?s)<v>(.*?)</v>`)
	for _, rm := range rowRe.FindAllStringSubmatch(text, -1) {
		row := []string{}
		for _, cm := range cellRe.FindAllStringSubmatch(rm[1], -1) {
			idx := len(row)
			attrs := cm[1]
			body := cm[2]
			if ref := refRe.FindStringSubmatch(attrs); len(ref) > 1 {
				idx = colIndex(ref[1]) - 1
			}
			for len(row) <= idx {
				row = append(row, "")
			}
			val := ""
			cellType := ""
			if tm := typeRe.FindStringSubmatch(attrs); len(tm) > 1 {
				cellType = tm[1]
			}
			if cellType == "s" {
				if vm := vRe.FindStringSubmatch(body); len(vm) > 1 {
					if i, err := strconv.Atoi(strings.TrimSpace(vm[1])); err == nil && i >= 0 && i < len(sharedStrings) {
						val = sharedStrings[i]
					}
				}
			} else if tm := textRe.FindStringSubmatch(body); len(tm) > 1 {
				val = html.UnescapeString(stripXML(tm[1]))
			} else if vm := vRe.FindStringSubmatch(body); len(vm) > 1 {
				val = html.UnescapeString(stripXML(vm[1]))
			}
			row[idx] = val
		}
		rows = append(rows, row)
	}
	return rows
}

func colIndex(s string) int {
	n := 0
	for _, r := range s {
		n = n*26 + int(r-'A'+1)
	}
	return n
}

func stripXML(s string) string {
	return regexp.MustCompile(`<[^>]+>`).ReplaceAllString(s, "")
}
