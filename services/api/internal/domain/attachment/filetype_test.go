package attachment

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Samples of each allowed type, built the way the real formats start.
var (
	samplePNG  = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
	sampleJPEG = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 32)...)
	sampleGIF  = append([]byte("GIF89a"), make([]byte, 32)...)
	sampleWebP = append([]byte("RIFF\x24\x00\x00\x00WEBPVP8 "), make([]byte, 32)...)
	samplePDF  = []byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n1 0 obj\n<<>>\nendobj\n")
	sampleText = []byte("Propuesta: año de evaluación\r\n\tcon tabulación y <p>marcas</p>\n")
)

// SampleDOCX builds a minimal Word package: a ZIP whose content index declares the main
// document of Word.
func SampleDOCX(t testing.TB) []byte {
	return zipWith(t, "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml")
}

func zipWith(t testing.TB, mainContentType string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create("[Content_Types].xml")
	require.NoError(t, err)
	_, err = f.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Override PartName="/word/document.xml" ContentType="` + mainContentType + `"/></Types>`))
	require.NoError(t, err)
	f, err = w.Create("word/document.xml")
	require.NoError(t, err)
	_, err = f.Write([]byte("<w:document/>"))
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return buf.Bytes()
}

// oleWith builds a compound file (OLE2) whose directory, in the sector after the header, holds
// one entry with the given stream name.
func oleWith(stream string) []byte {
	out := make([]byte, 1536)
	copy(out, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
	entry := out[512+128:]
	name := utf16.Encode([]rune(stream))
	for i, r := range name {
		binary.LittleEndian.PutUint16(entry[i*2:], r)
	}
	binary.LittleEndian.PutUint16(entry[64:], uint16((len(name)+1)*2))
	return out
}

func detect(content []byte) string {
	return DetectProposalType(bytes.NewReader(content), int64(len(content)))
}

func TestDetectProposalType(t *testing.T) {
	t.Run("[INS-11] recognizes every allowed type by its content", func(t *testing.T) {
		assert.Equal(t, "image/png", detect(samplePNG))
		assert.Equal(t, "image/jpeg", detect(sampleJPEG))
		assert.Equal(t, "image/gif", detect(sampleGIF))
		assert.Equal(t, "image/gif", detect(append([]byte("GIF87a"), make([]byte, 8)...)))
		assert.Equal(t, "image/webp", detect(sampleWebP))
		assert.Equal(t, "application/pdf", detect(samplePDF))
		assert.Equal(t, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", detect(SampleDOCX(t)))
		assert.Equal(t, "application/msword", detect(oleWith("WordDocument")))
		assert.Equal(t, "text/plain", detect(sampleText))
		assert.Equal(t, "text/plain", detect([]byte("\xff\xfeH\x00o\x00l\x00a\x00")), "UTF-16 with its byte order mark is text")
		assert.Equal(t, "text/plain", detect([]byte("\xfe\xff\x00H\x00o")), "UTF-16 big endian with its byte order mark is text")
	})

	t.Run("[INS-11] content that is none of the allowed types is not recognized", func(t *testing.T) {
		assert.Equal(t, "", detect([]byte("MZ\x90\x00\x03\x00\x00\x00")), "an executable")
		assert.Equal(t, "", detect(append([]byte("BM"), make([]byte, 30)...)), "a BMP image")
		assert.Equal(t, "", detect(zipWith(t, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml")), "an Excel package is a ZIP but not a Word document")
		assert.Equal(t, "", detect([]byte("PK\x03\x04not really a zip")), "a broken ZIP")
		assert.Equal(t, "", detect(oleWith("Workbook")), "an Excel compound file is OLE2 but not a Word document")
		assert.Equal(t, "", detect(append([]byte("texto que sigue "), 0x00, 0x01, 0x02)), "text with binary control bytes further on")
		assert.Equal(t, "", detect(append(bytes.Repeat([]byte("a"), 4096), 0x00)), "a binary byte after the first bytes still counts")
	})
}

func TestAllowedProposalType(t *testing.T) {
	t.Run("[INS-12][648-AC-01] only the allowed types are served as they are", func(t *testing.T) {
		for _, mime := range []string{"image/jpeg", "image/png", "image/gif", "image/webp", "application/pdf", "text/plain", "application/msword",
			"application/vnd.openxmlformats-officedocument.wordprocessingml.document"} {
			assert.True(t, IsAllowedProposalType(mime), mime)
		}
		assert.False(t, IsAllowedProposalType("text/html"))
		assert.False(t, IsAllowedProposalType(""))
	})
}
