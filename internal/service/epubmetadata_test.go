package service

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"path"
	"strings"
	"testing"
)

func testEPUB(t *testing.T) []byte {
	return testEPUBVersion(t, "3.0", true)
}

func testEPUBVersion(t *testing.T, version string, declaredCover bool) []byte {
	return testEPUBVersionWithCoverPage(t, version, declaredCover, declaredCover)
}

func testEPUBVersionWithCoverPage(t *testing.T, version string, declaredCover, hasCoverPage bool) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	mime, _ := w.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	_, _ = mime.Write([]byte("application/epub+zip"))
	coverProperty := ""
	if declaredCover && version != "2.0" {
		coverProperty = ` properties="cover-image"`
	}
	coverPageOPF := ""
	spineOPF := `<spine/>`
	coverPageEntry := ""
	if hasCoverPage {
		coverPageOPF = `<item id="cover-page" href="cover-page.xhtml" media-type="application/xhtml+xml"/><item id="chapter" href="chapter.xhtml" media-type="application/xhtml+xml"/>`
		spineOPF = `<spine><itemref idref="chapter"/><itemref idref="cover-page"/></spine>`
		coverPageEntry = `<html xmlns="http://www.w3.org/1999/xhtml"><body><img src="cover.png" alt="Cover"/></body></html>`
	}
	entries := map[string]string{
		"META-INF/container.xml": `<?xml version="1.0"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
		"OEBPS/content.opf":      `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" xmlns:dc="http://purl.org/dc/elements/1.1/" version="` + version + `"><metadata><dc:title>Old title</dc:title><dc:creator>Old author</dc:creator><dc:description>Old description</dc:description><dc:language>en</dc:language><dc:publisher>Old press</dc:publisher></metadata><manifest><item id="cover" href="cover.png" media-type="image/png"` + coverProperty + `/>` + coverPageOPF + `</manifest>` + spineOPF + `</package>`,
		"OEBPS/cover.png":        "old cover",
	}
	if hasCoverPage {
		entries["OEBPS/cover-page.xhtml"] = coverPageEntry
		entries["OEBPS/chapter.xhtml"] = `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>Chapter one</p></body></html>`
	}
	for name, data := range entries {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestEPUBInspectAndEdit(t *testing.T) {
	original := testEPUB(t)
	metadata, err := EPUBInspect(original)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.EPUBVersion != "3.0" || metadata.Title != "Old title" || metadata.Author != "Old author" || metadata.CoverData != base64.StdEncoding.EncodeToString([]byte("old cover")) {
		t.Fatalf("unexpected metadata: %#v", metadata)
	}
	var coverBuffer bytes.Buffer
	coverImage := image.NewRGBA(image.Rect(0, 0, 1, 1))
	coverImage.Set(0, 0, color.White)
	if err := png.Encode(&coverBuffer, coverImage); err != nil {
		t.Fatal(err)
	}
	cover := coverBuffer.Bytes()
	updated, err := EPUBEdit(original, "New title", "New author", "New description", "fr", "New press", cover)
	if err != nil {
		t.Fatal(err)
	}
	metadata, err = EPUBInspect(updated)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Title != "New title" || metadata.Author != "New author" || metadata.Language != "fr" || metadata.Publisher != "New press" || metadata.CoverData != base64.StdEncoding.EncodeToString(cover) {
		t.Fatalf("edit was not retained: %#v", metadata)
	}
	archive, err := openEPUB(updated)
	if err != nil {
		t.Fatal(err)
	}
	var pkg epubPackage
	if err := xml.Unmarshal(archive.files[archive.packagePath], &pkg); err != nil {
		t.Fatal(err)
	}
	if len(pkg.Spine.Items) < 2 || pkg.Spine.Items[0].IDRef != "cover-page" || pkg.Spine.Items[1].IDRef != "chapter" {
		t.Fatalf("existing cover page was not moved to the front: %#v", pkg.Spine.Items)
	}
}

func TestEPUBEditAddsCoverDeclarationWhenMissing(t *testing.T) {
	var imageData bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.White)
	if err := png.Encode(&imageData, img); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"3.0", "2.0"} {
		for _, hasCoverPage := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/cover-page-%t", version, hasCoverPage), func(t *testing.T) {
				updated, err := EPUBEdit(testEPUBVersionWithCoverPage(t, version, false, hasCoverPage), "", "", "", "", "", imageData.Bytes())
				if err != nil {
					t.Fatal(err)
				}
				metadata, err := EPUBInspect(updated)
				if err != nil {
					t.Fatal(err)
				}
				if metadata.CoverData == "" || metadata.CoverType != "image/png" {
					t.Fatalf("cover not recognized: %#v", metadata)
				}
				a, err := openEPUB(updated)
				if err != nil {
					t.Fatal(err)
				}
				opf := string(a.files[a.packagePath])
				if strings.Count(opf, `xmlns="http://www.idpf.org/2007/opf"`) != 1 || strings.Contains(opf, "_xmlns") {
					t.Fatalf("rewritten OPF has duplicate or malformed namespace declarations: %s", opf)
				}
				if version == "2.0" && !strings.Contains(opf, `name="cover"`) {
					t.Fatalf("EPUB 2 cover metadata missing: %s", opf)
				}
				if version != "2.0" && !strings.Contains(opf, "cover-image") {
					t.Fatalf("EPUB 3 cover-image property missing: %s", opf)
				}
				var pkg epubPackage
				if err := xml.Unmarshal(a.files[a.packagePath], &pkg); err != nil {
					t.Fatal(err)
				}
				if len(pkg.Spine.Items) == 0 || pkg.Spine.Items[0].IDRef == "chapter" {
					t.Fatalf("cover page is not first in reading order: %#v", pkg.Spine.Items)
				}
				pagePath := ""
				imagePath := ""
				coverID := ""
				for _, meta := range pkg.Metadata.Meta {
					if meta.Name == "cover" {
						coverID = meta.Content
					}
				}
				for _, item := range pkg.Manifest.Items {
					if item.ID == pkg.Spine.Items[0].IDRef {
						pagePath = path.Join(path.Dir(a.packagePath), item.Href)
					}
					if item.ID == coverID || strings.Contains(" "+item.Properties+" ", " cover-image ") {
						imagePath = path.Join(path.Dir(a.packagePath), item.Href)
					}
				}
				if pagePath == "" || imagePath == "" || !epubContentReferencesImage(a.files[pagePath], pagePath, imagePath) {
					t.Fatalf("first page does not display the cover image: %s", pagePath)
				}
				if hasCoverPage && pkg.Spine.Items[0].IDRef != "cover-page" {
					t.Fatalf("existing cover page was not reused: %#v", pkg.Spine.Items)
				}
			})
		}
	}
}

func TestEPUBRejectsInvalidArchive(t *testing.T) {
	if _, err := EPUBInspect([]byte("not an epub")); err == nil {
		t.Fatal("expected invalid EPUB to be rejected")
	}
}

func TestEPUBEditAcceptsAndNormalizesMisorderedMimetype(t *testing.T) {
	original := testEPUB(t)
	reader, err := zip.NewReader(bytes.NewReader(original), int64(len(original)))
	if err != nil {
		t.Fatal(err)
	}
	var reordered bytes.Buffer
	writer := zip.NewWriter(&reordered)
	orderedFiles := make([]*zip.File, 0, len(reader.File))
	for _, file := range reader.File {
		if file.Name == "META-INF/container.xml" {
			orderedFiles = append(orderedFiles, file)
		}
	}
	for _, file := range reader.File {
		if file.Name != "mimetype" && file.Name != "META-INF/container.xml" {
			orderedFiles = append(orderedFiles, file)
		}
	}
	for _, file := range reader.File {
		if file.Name == "mimetype" {
			orderedFiles = append(orderedFiles, file)
		}
	}
	for _, file := range orderedFiles {
		input, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, readErr := io.ReadAll(input)
		closeErr := input.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
		header := file.FileHeader
		output, err := writer.CreateHeader(&header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := output.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := EPUBInspect(reordered.Bytes()); err != nil {
		t.Fatalf("inspection rejected an EPUB whose mimetype entry is not first: %v", err)
	}
	updated, err := EPUBEdit(reordered.Bytes(), "Updated title", "", "", "", "", nil)
	if err != nil {
		t.Fatalf("editing EPUB with misordered mimetype failed: %v", err)
	}
	updatedReader, err := zip.NewReader(bytes.NewReader(updated), int64(len(updated)))
	if err != nil {
		t.Fatal(err)
	}
	if len(updatedReader.File) == 0 || updatedReader.File[0].Name != "mimetype" || updatedReader.File[0].Method != zip.Store {
		t.Fatal("edited EPUB did not put the uncompressed mimetype entry first")
	}
}

func TestEPUBUploadSizeLimit(t *testing.T) {
	if err := validateEPUBUploadSize(maxEPUBUploadBytes); err != nil {
		t.Fatalf("100 MiB EPUB should be allowed: %v", err)
	}
	if err := validateEPUBUploadSize(maxEPUBUploadBytes + 1); err == nil {
		t.Fatal("EPUB larger than 100 MiB should be rejected")
	}
}

func TestReadableEPUBDescriptionRemovesMarkupAndDecodesEntities(t *testing.T) {
	input := `&ldquo;In <i>Nuclear War</i>&rdquo;&mdash;<b>Review</b><br><br>Another&nbsp;paragraph.`
	got := readableEPUBDescription(input)
	want := "“In Nuclear War”—Review\n\nAnother paragraph."
	if got != want {
		t.Fatalf("readableEPUBDescription() = %q, want %q", got, want)
	}
}
