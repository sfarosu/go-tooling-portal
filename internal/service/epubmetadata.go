package service

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	stdhtml "html"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
)

const maxEPUBEntries = 20000
const maxEPUBUploadBytes int64 = 100 << 20
const maxEPUBExpandedBytes int64 = 512 << 20

var epubHTMLTag = regexp.MustCompile(`<[^>]*>`)
var epubHTMLBreak = regexp.MustCompile(`(?i)<\s*(br\b[^>]*|/p\s*|/div\s*|/li\s*)>`)
var epubExcessNewlines = regexp.MustCompile(`\n{3,}`)

type EPUBMetadata struct {
	EPUBVersion string `json:"epubVersion"`
	Title       string `json:"title"`
	Author      string `json:"author"`
	Description string `json:"description"`
	Language    string `json:"language"`
	Publisher   string `json:"publisher"`
	CoverData   string `json:"coverData,omitempty"`
	CoverType   string `json:"coverType,omitempty"`
}

type epubPackage struct {
	Version  string `xml:"version,attr"`
	Metadata struct {
		Title       string `xml:"http://purl.org/dc/elements/1.1/ title"`
		Creator     string `xml:"http://purl.org/dc/elements/1.1/ creator"`
		Description string `xml:"http://purl.org/dc/elements/1.1/ description"`
		Language    string `xml:"http://purl.org/dc/elements/1.1/ language"`
		Publisher   string `xml:"http://purl.org/dc/elements/1.1/ publisher"`
		Meta        []struct {
			Name    string `xml:"name,attr"`
			Content string `xml:"content,attr"`
		} `xml:"meta"`
	} `xml:"metadata"`
	Manifest struct {
		Items []struct {
			ID         string `xml:"id,attr"`
			Href       string `xml:"href,attr"`
			MediaType  string `xml:"media-type,attr"`
			Properties string `xml:"properties,attr"`
		} `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		Items []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

type epubArchive struct {
	files       map[string][]byte
	order       []string
	packagePath string
}

func openEPUB(data []byte) (*epubArchive, error) {
	if err := validateEPUBUploadSize(int64(len(data))); err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("file is not a valid EPUB zip archive")
	}
	if len(zr.File) == 0 || len(zr.File) > maxEPUBEntries {
		return nil, errors.New("EPUB has an invalid number of archive entries")
	}
	mimetypeFound := false
	for _, f := range zr.File {
		if f.Name != "mimetype" {
			continue
		}
		if f.Method != zip.Store {
			return nil, errors.New("EPUB mimetype entry must be uncompressed")
		}
		mimetypeFound = true
	}
	if !mimetypeFound {
		return nil, errors.New("EPUB mimetype entry is missing")
	}
	a := &epubArchive{files: make(map[string][]byte), order: make([]string, 0, len(zr.File))}
	var expanded int64
	for _, f := range zr.File {
		name := path.Clean(f.Name)
		if strings.HasPrefix(name, "../") || strings.HasPrefix(name, "/") {
			return nil, errors.New("EPUB contains an unsafe archive path")
		}
		if f.UncompressedSize64 > uint64(maxEPUBExpandedBytes-expanded) {
			return nil, errors.New("EPUB expands beyond the 512 MiB processing limit")
		}
		expanded += int64(f.UncompressedSize64)
		if f.FileInfo().IsDir() {
			continue
		}
		if _, duplicate := a.files[name]; duplicate {
			return nil, errors.New("EPUB contains duplicate archive paths")
		}
		r, err := f.Open()
		if err != nil {
			return nil, errors.New("EPUB contains an unreadable entry")
		}
		b, readErr := io.ReadAll(io.LimitReader(r, int64(f.UncompressedSize64)+1))
		closeErr := r.Close()
		if readErr != nil || closeErr != nil || uint64(len(b)) != f.UncompressedSize64 {
			return nil, errors.New("EPUB contains an invalid archive entry")
		}
		a.files[name] = b
		a.order = append(a.order, name)
	}
	if string(a.files["mimetype"]) != "application/epub+zip" {
		return nil, errors.New("EPUB mimetype entry is invalid")
	}
	container := a.files["META-INF/container.xml"]
	var c struct {
		Rootfiles []struct {
			FullPath string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if xml.Unmarshal(container, &c) != nil || len(c.Rootfiles) == 0 {
		return nil, errors.New("EPUB package document is missing")
	}
	a.packagePath = path.Clean(c.Rootfiles[0].FullPath)
	if a.files[a.packagePath] == nil {
		return nil, errors.New("EPUB package document is missing")
	}
	return a, nil
}

func validateEPUBUploadSize(size int64) error {
	if size > maxEPUBUploadBytes {
		return errors.New("EPUB file exceeds the 100 MiB upload limit")
	}
	return nil
}

func EPUBInspect(data []byte) (EPUBMetadata, error) {
	a, err := openEPUB(data)
	if err != nil {
		return EPUBMetadata{}, err
	}
	p, err := parseEPUBPackage(a)
	if err != nil {
		return EPUBMetadata{}, err
	}
	m := EPUBMetadata{EPUBVersion: p.Version, Title: p.Metadata.Title, Author: p.Metadata.Creator, Description: readableEPUBDescription(p.Metadata.Description), Language: p.Metadata.Language, Publisher: p.Metadata.Publisher}
	coverID := ""
	for _, meta := range p.Metadata.Meta {
		if meta.Name == "cover" {
			coverID = meta.Content
		}
	}
	for _, item := range p.Manifest.Items {
		if strings.Contains(" "+item.Properties+" ", " cover-image ") || item.ID == coverID {
			href := path.Clean(path.Join(path.Dir(a.packagePath), item.Href))
			if b := a.files[href]; b != nil {
				m.CoverData = base64.StdEncoding.EncodeToString(b)
				m.CoverType = item.MediaType
				break
			}
		}
	}
	return m, nil
}

func readableEPUBDescription(value string) string {
	value = epubHTMLBreak.ReplaceAllString(value, "\n")
	value = epubHTMLTag.ReplaceAllString(value, "")
	value = stdhtml.UnescapeString(value)
	lines := strings.Split(value, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	value = strings.Join(lines, "\n")
	return strings.TrimSpace(epubExcessNewlines.ReplaceAllString(value, "\n\n"))
}

func parseEPUBPackage(a *epubArchive) (epubPackage, error) {
	var p epubPackage
	if err := xml.Unmarshal(a.files[a.packagePath], &p); err != nil {
		return p, errors.New("EPUB package document is invalid XML")
	}
	return p, nil
}

func EPUBEdit(data []byte, title, author, description, language, publisher string, cover []byte) ([]byte, error) {
	a, err := openEPUB(data)
	if err != nil {
		return nil, err
	}
	p, err := parseEPUBPackage(a)
	if err != nil {
		return nil, err
	}
	if len(cover) > 0 {
		config, format, decodeErr := image.DecodeConfig(bytes.NewReader(cover))
		if decodeErr != nil || (format != "jpeg" && format != "png") || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 40_000_000 {
			return nil, errors.New("replacement cover must be a valid JPEG or PNG no larger than 40 megapixels")
		}
		coverID := ""
		coverHref := ""
		coverMediaType := ""
		for _, meta := range p.Metadata.Meta {
			if meta.Name == "cover" {
				coverID = meta.Content
			}
		}
		for _, item := range p.Manifest.Items {
			if strings.Contains(" "+item.Properties+" ", " cover-image ") || item.ID == coverID {
				coverHref = item.Href
				coverMediaType = item.MediaType
				break
			}
		}
		if coverHref == "" {
			ext, mediaType := ".png", "image/png"
			if format == "jpeg" {
				ext, mediaType = ".jpg", "image/jpeg"
			}
			for suffix := 0; ; suffix++ {
				id := "portal-cover-image"
				filename := "cover-edited" + ext
				if suffix > 0 {
					id = fmt.Sprintf("portal-cover-image-%d", suffix)
					filename = fmt.Sprintf("cover-edited-%d%s", suffix, ext)
				}
				used := false
				for _, item := range p.Manifest.Items {
					if item.ID == id {
						used = true
						break
					}
				}
				href := filename
				archivePath := path.Clean(path.Join(path.Dir(a.packagePath), href))
				if !used && a.files[archivePath] == nil {
					updatedPackage, injectErr := injectCoverDeclaration(a.files[a.packagePath], p.Version, id, href, mediaType)
					if injectErr != nil {
						return nil, injectErr
					}
					a.files[a.packagePath] = updatedPackage
					a.files[archivePath] = cover
					a.order = append(a.order, archivePath)
					coverHref = href
					break
				}
			}
		} else {
			if (format == "jpeg" && coverMediaType != "image/jpeg") || (format == "png" && coverMediaType != "image/png") {
				return nil, errors.New("replacement cover format must match the EPUB's current cover format")
			}
			a.files[path.Clean(path.Join(path.Dir(a.packagePath), coverHref))] = cover
		}
		coverPath := path.Clean(path.Join(path.Dir(a.packagePath), coverHref))
		updatedPackage, coverPagePath, coverPageID, pageData, pageChanged, pageAdded, pageErr := ensureCoverPage(a.files[a.packagePath], a.packagePath, a.files, coverPath)
		if pageErr != nil {
			return nil, pageErr
		}
		if pageChanged {
			a.files[coverPagePath] = pageData
		}
		if pageAdded {
			a.order = append(a.order, coverPagePath)
		}
		a.files[a.packagePath], err = moveCoverPageFirst(updatedPackage, coverPageID, pageAdded, coverPagePath)
		if err != nil {
			return nil, err
		}
	}
	changes := map[string]string{"title": title, "creator": author, "description": description, "language": language, "publisher": publisher}
	updated, err := rewriteMetadata(a.files[a.packagePath], changes)
	if err != nil {
		return nil, err
	}
	a.files[a.packagePath] = updated
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	writeEntry := func(name string, method uint16) error {
		header := &zip.FileHeader{Name: name, Method: method}
		w, err := zw.CreateHeader(header)
		if err != nil {
			return fmt.Errorf("write EPUB: %w", err)
		}
		if _, err := w.Write(a.files[name]); err != nil {
			return fmt.Errorf("write EPUB: %w", err)
		}
		return nil
	}
	if err := writeEntry("mimetype", zip.Store); err != nil {
		return nil, err
	}
	for _, name := range a.order {
		if name == "mimetype" {
			continue
		}
		if err := writeEntry(name, zip.Deflate); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func injectCoverDeclaration(src []byte, version, id, href, mediaType string) ([]byte, error) {
	const opfNamespace = "http://www.idpf.org/2007/opf"
	manifest, err := findXMLElement(src, opfNamespace, "manifest")
	if err != nil {
		return nil, errors.New("EPUB package document is invalid XML")
	}
	itemTag := qualifiedChildName(manifest.name, "item")
	item := fmt.Sprintf(`<%s id="%s" href="%s" media-type="%s"`, itemTag, escapeXMLAttribute(id), escapeXMLAttribute(href), escapeXMLAttribute(mediaType))
	if version != "2.0" {
		item += ` properties="cover-image"`
	}
	item += "/>"
	edits := []xmlByteEdit{{start: manifest.endTagStart, end: manifest.endTagStart, replacement: []byte(item)}}
	if version == "2.0" {
		metadata, err := findXMLElement(src, opfNamespace, "metadata")
		if err != nil {
			return nil, errors.New("EPUB package document is missing metadata")
		}
		metaTag := qualifiedChildName(metadata.name, "meta")
		meta := fmt.Sprintf(`<%s name="cover" content="%s"/>`, metaTag, escapeXMLAttribute(id))
		edits = append(edits, xmlByteEdit{start: metadata.endTagStart, end: metadata.endTagStart, replacement: []byte(meta)})
	}
	updated, err := applyXMLByteEdits(src, edits)
	if err != nil {
		return nil, errors.New("EPUB package document is missing metadata or manifest")
	}
	return updated, nil
}

func ensureCoverPage(src []byte, packagePath string, files map[string][]byte, coverPath string) ([]byte, string, string, []byte, bool, bool, error) {
	var p epubPackage
	if err := xml.Unmarshal(src, &p); err != nil {
		return nil, "", "", nil, false, false, errors.New("EPUB package document is invalid XML")
	}
	manifestByID := make(map[string]string, len(p.Manifest.Items))
	manifestMediaByID := make(map[string]string, len(p.Manifest.Items))
	usedIDs := make(map[string]bool, len(p.Manifest.Items))
	for _, item := range p.Manifest.Items {
		manifestByID[item.ID] = path.Clean(path.Join(path.Dir(packagePath), stripURLSuffix(item.Href)))
		manifestMediaByID[item.ID] = item.MediaType
		usedIDs[item.ID] = true
	}
	var namedCoverPagePath, namedCoverPageID string
	for _, spineItem := range p.Spine.Items {
		pagePath := manifestByID[spineItem.IDRef]
		if pagePath == "" {
			continue
		}
		pageData := files[pagePath]
		if len(pageData) > 0 && epubContentReferencesImage(pageData, pagePath, coverPath) {
			return src, pagePath, spineItem.IDRef, nil, false, false, nil
		}
		isXHTML := manifestMediaByID[spineItem.IDRef] == "application/xhtml+xml" || strings.HasSuffix(strings.ToLower(pagePath), ".xhtml") || strings.HasSuffix(strings.ToLower(pagePath), ".html")
		if isXHTML && namedCoverPagePath == "" && strings.Contains(strings.ToLower(path.Base(pagePath)), "cover") {
			namedCoverPagePath, namedCoverPageID = pagePath, spineItem.IDRef
		}
	}
	if namedCoverPagePath != "" {
		return src, namedCoverPagePath, namedCoverPageID, generatedCoverPage(namedCoverPagePath, coverPath), true, false, nil
	}

	pageID, pageName := "portal-cover-page", "portal-cover.xhtml"
	for suffix := 1; usedIDs[pageID] || files[path.Clean(path.Join(path.Dir(packagePath), pageName))] != nil; suffix++ {
		pageID = fmt.Sprintf("portal-cover-page-%d", suffix)
		pageName = fmt.Sprintf("portal-cover-%d.xhtml", suffix)
	}
	pagePath := path.Clean(path.Join(path.Dir(packagePath), pageName))
	pageData := generatedCoverPage(pagePath, coverPath)
	return src, pagePath, pageID, pageData, true, true, nil
}

func generatedCoverPage(pagePath, coverPath string) []byte {
	imageHref := escapeURLPath(relativeArchivePath(path.Dir(pagePath), coverPath))
	return fmt.Appendf(nil, `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xml:lang="en">
<head><title>Cover</title><meta http-equiv="Content-Type" content="application/xhtml+xml; charset=utf-8"/><style>html,body{height:100%%;margin:0}.cover{height:100%%;text-align:center}.cover img{max-width:100%%;max-height:100%%;vertical-align:middle}</style></head>
<body><div class="cover"><img src="%s" alt="Book cover"/></div></body>
</html>`, imageHref)
}

func moveCoverPageFirst(src []byte, coverPageID string, addManifestItem bool, coverPagePath string) ([]byte, error) {
	const opfNamespace = "http://www.idpf.org/2007/opf"
	spine, err := findXMLElement(src, opfNamespace, "spine")
	if err != nil {
		return nil, errors.New("EPUB package document has no spine")
	}
	itemRefTag := qualifiedChildName(spine.name, "itemref")
	itemRef := fmt.Appendf(nil, `<%s idref="%s"/>`, itemRefTag, escapeXMLAttribute(coverPageID))
	edits := []xmlByteEdit{}
	if spine.selfClosing {
		openTag := expandXMLStartTag(src[spine.start:spine.startTagEnd])
		replacement := append([]byte{}, openTag...)
		replacement = append(replacement, itemRef...)
		replacement = append(replacement, []byte(`</`+spine.name+`>`)...)
		edits = append(edits, xmlByteEdit{start: spine.start, end: spine.end, replacement: replacement})
	} else {
		edits = append(edits, xmlByteEdit{start: spine.startTagEnd, end: spine.startTagEnd, replacement: itemRef})
		if existing, found, err := findSpineItemRef(src, coverPageID); err != nil {
			return nil, err
		} else if found {
			edits = append(edits, xmlByteEdit{start: existing.start, end: existing.end})
		}
	}
	if addManifestItem {
		manifest, err := findXMLElement(src, opfNamespace, "manifest")
		if err != nil {
			return nil, errors.New("EPUB package document has no manifest")
		}
		itemTag := qualifiedChildName(manifest.name, "item")
		item := fmt.Sprintf(`<%s id="%s" href="%s" media-type="application/xhtml+xml"/>`, itemTag, escapeXMLAttribute(coverPageID), escapeXMLAttribute(path.Base(coverPagePath)))
		edits = append(edits, xmlByteEdit{start: manifest.endTagStart, end: manifest.endTagStart, replacement: []byte(item)})
	}
	return applyXMLByteEdits(src, edits)
}

func findSpineItemRef(src []byte, idref string) (xmlElementRange, bool, error) {
	const opfNamespace = "http://www.idpf.org/2007/opf"
	decoder := xml.NewDecoder(bytes.NewReader(src))
	var offset int64
	insideSpine := false
	depth := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return xmlElementRange{}, false, nil
		}
		if err != nil {
			return xmlElementRange{}, false, errors.New("EPUB package document is invalid XML")
		}
		tokenStart, tokenEnd := int(offset), int(decoder.InputOffset())
		offset = decoder.InputOffset()
		switch current := token.(type) {
		case xml.StartElement:
			if !insideSpine && current.Name.Space == opfNamespace && current.Name.Local == "spine" {
				insideSpine = true
				depth = 1
				continue
			}
			if insideSpine {
				if depth == 1 && current.Name.Space == opfNamespace && current.Name.Local == "itemref" && attributeValue(current, "idref") == idref {
					item, err := readXMLElementRange(decoder, src, tokenStart, tokenEnd)
					return item, true, err
				}
				depth++
			}
		case xml.EndElement:
			if insideSpine {
				depth--
				if depth == 0 {
					insideSpine = false
				}
			}
		}
	}
}

func epubContentReferencesImage(content []byte, contentPath, imagePath string) bool {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	for {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		for _, attr := range start.Attr {
			if attr.Name.Local != "src" && attr.Name.Local != "href" {
				continue
			}
			parsed, err := url.Parse(attr.Value)
			if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.Path == "" {
				continue
			}
			decoded, err := url.PathUnescape(parsed.Path)
			if err != nil {
				continue
			}
			if path.Clean(path.Join(path.Dir(contentPath), decoded)) == imagePath {
				return true
			}
		}
	}
}

func attributeValue(element xml.StartElement, name string) string {
	for _, attr := range element.Attr {
		if attr.Name.Local == name {
			return attr.Value
		}
	}
	return ""
}

func stripURLSuffix(value string) string {
	if i := strings.IndexAny(value, "?#"); i >= 0 {
		return value[:i]
	}
	return value
}

func relativeArchivePath(fromDir, toPath string) string {
	fromDir = path.Clean(fromDir)
	if fromDir == "." {
		fromDir = ""
	}
	fromDir = strings.Trim(fromDir, "/")
	fromParts := []string{}
	if fromDir != "" {
		fromParts = strings.Split(fromDir, "/")
	}
	toPath = strings.Trim(path.Clean(toPath), "/")
	toParts := []string{}
	if toPath != "" {
		toParts = strings.Split(toPath, "/")
	}
	common := 0
	for common < len(fromParts) && common < len(toParts) && fromParts[common] == toParts[common] {
		common++
	}
	parts := make([]string, 0, len(fromParts)-common+len(toParts)-common)
	for i := common; i < len(fromParts); i++ {
		parts = append(parts, "..")
	}
	parts = append(parts, toParts[common:]...)
	return strings.Join(parts, "/")
}

func escapeURLPath(value string) string {
	parts := strings.Split(value, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func rewriteMetadata(src []byte, changes map[string]string) ([]byte, error) {
	const (
		opfNamespace = "http://www.idpf.org/2007/opf"
		dcNamespace  = "http://purl.org/dc/elements/1.1/"
	)
	metadata, err := findXMLElement(src, opfNamespace, "metadata")
	if err != nil {
		return nil, errors.New("EPUB package document has no metadata section")
	}
	dec := xml.NewDecoder(bytes.NewReader(src))
	var offset int64
	seen := map[string]bool{}
	edits := []xmlByteEdit{}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("EPUB package document is invalid XML")
		}
		tokenStart, tokenEnd := int(offset), int(dec.InputOffset())
		offset = dec.InputOffset()
		if start, ok := tok.(xml.StartElement); ok && start.Name.Space == "http://purl.org/dc/elements/1.1/" {
			if value, exists := changes[start.Name.Local]; exists && value != "" {
				element, err := readXMLElementRange(dec, src, tokenStart, tokenEnd)
				if err != nil {
					return nil, errors.New("EPUB package document is invalid XML")
				}
				escapedValue := escapeXMLText(value)
				if element.selfClosing {
					openTag := expandXMLStartTag(src[element.start:element.startTagEnd])
					replacement := append([]byte{}, openTag...)
					replacement = append(replacement, escapedValue...)
					replacement = append(replacement, []byte(`</`+element.name+`>`)...)
					edits = append(edits, xmlByteEdit{start: element.start, end: element.end, replacement: replacement})
				} else {
					edits = append(edits, xmlByteEdit{start: element.startTagEnd, end: element.endTagStart, replacement: escapedValue})
				}
				seen[start.Name.Local] = true
				offset = int64(element.end)
			}
		}
	}
	var additions strings.Builder
	for _, key := range []string{"title", "creator", "description", "language", "publisher"} {
		value := changes[key]
		if value == "" || seen[key] {
			continue
		}
		fmt.Fprintf(&additions, `<dc:%s xmlns:dc="%s">%s</dc:%s>`, key, dcNamespace, escapeXMLText(value), key)
	}
	if additions.Len() > 0 {
		edits = append(edits, xmlByteEdit{start: metadata.endTagStart, end: metadata.endTagStart, replacement: []byte(additions.String())})
	}
	return applyXMLByteEdits(src, edits)
}

type xmlElementRange struct {
	start       int
	startTagEnd int
	endTagStart int
	end         int
	name        string
	selfClosing bool
}

type xmlByteEdit struct {
	start       int
	end         int
	replacement []byte
}

func findXMLElement(src []byte, namespace, local string) (xmlElementRange, error) {
	decoder := xml.NewDecoder(bytes.NewReader(src))
	var offset int64
	for {
		token, err := decoder.Token()
		if err != nil {
			return xmlElementRange{}, err
		}
		tokenStart, tokenEnd := int(offset), int(decoder.InputOffset())
		offset = decoder.InputOffset()
		if start, ok := token.(xml.StartElement); ok && start.Name.Space == namespace && start.Name.Local == local {
			return readXMLElementRange(decoder, src, tokenStart, tokenEnd)
		}
	}
}

func readXMLElementRange(decoder *xml.Decoder, src []byte, startOffset, startTagEnd int) (xmlElementRange, error) {
	name := rawXMLName(src[startOffset:startTagEnd])
	rawStart := bytes.TrimSpace(src[startOffset:startTagEnd])
	element := xmlElementRange{start: startOffset, startTagEnd: startTagEnd, name: name, selfClosing: bytes.HasSuffix(rawStart, []byte("/>"))}
	depth := 1
	var offset int64 = int64(startTagEnd)
	for depth > 0 {
		token, err := decoder.Token()
		if err != nil {
			return xmlElementRange{}, err
		}
		tokenStart, tokenEnd := int(offset), int(decoder.InputOffset())
		offset = decoder.InputOffset()
		switch token.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
			if depth == 0 {
				element.endTagStart = tokenStart
				element.end = tokenEnd
			}
		}
	}
	return element, nil
}

func rawXMLName(startTag []byte) string {
	startTag = bytes.TrimSpace(startTag)
	if len(startTag) == 0 || startTag[0] != '<' {
		return ""
	}
	startTag = startTag[1:]
	end := bytes.IndexAny(startTag, " \t\r\n/>")
	if end < 0 {
		return string(startTag)
	}
	return string(startTag[:end])
}

func expandXMLStartTag(startTag []byte) []byte {
	trimmed := bytes.TrimRight(startTag, " \t\r\n")
	if bytes.HasSuffix(trimmed, []byte("/>")) {
		return append(bytes.Clone(trimmed[:len(trimmed)-2]), '>')
	}
	return bytes.Clone(startTag)
}

func qualifiedChildName(parentName, local string) string {
	if colon := strings.IndexByte(parentName, ':'); colon >= 0 {
		return parentName[:colon+1] + local
	}
	return local
}

func escapeXMLText(value string) []byte {
	var escaped bytes.Buffer
	_ = xml.EscapeText(&escaped, []byte(value))
	return escaped.Bytes()
}

func escapeXMLAttribute(value string) string {
	return string(escapeXMLText(value))
}

func applyXMLByteEdits(src []byte, edits []xmlByteEdit) ([]byte, error) {
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	updated := bytes.Clone(src)
	previousStart := len(src) + 1
	for _, edit := range edits {
		if edit.start < 0 || edit.end < edit.start || edit.end > len(src) || edit.end > previousStart {
			return nil, errors.New("could not safely update EPUB package XML")
		}
		replacement := make([]byte, 0, len(updated)-(edit.end-edit.start)+len(edit.replacement))
		replacement = append(replacement, updated[:edit.start]...)
		replacement = append(replacement, edit.replacement...)
		replacement = append(replacement, updated[edit.end:]...)
		updated = replacement
		previousStart = edit.start
	}
	return updated, nil
}
