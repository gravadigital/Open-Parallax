package attachment

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
)

// MIME types of the proposal files the product accepts (INS-05).
const (
	TypeJPEG = "image/jpeg"
	TypePNG  = "image/png"
	TypeGIF  = "image/gif"
	TypeWebP = "image/webp"
	TypePDF  = "application/pdf"
	TypeTXT  = "text/plain"
	TypeDOC  = "application/msword"
	TypeDOCX = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
)

// AllowedProposalTypes maps every allowed MIME type to the readable name the upload error lists.
var AllowedProposalTypes = map[string]string{
	TypeJPEG: "JPEG Image",
	TypePNG:  "PNG Image",
	TypeGIF:  "GIF Image",
	TypeWebP: "WebP Image",
	TypePDF:  "PDF Document",
	TypeTXT:  "Text Document",
	TypeDOC:  "Word Document",
	TypeDOCX: "Word Document (DOCX)",
}

// IsAllowedProposalType reports whether mime is one of the allowed proposal types.
func IsAllowedProposalType(mime string) bool {
	_, ok := AllowedProposalTypes[mime]
	return ok
}

// docxMainContentType is what the content index of a Word package declares for its main part.
const docxMainContentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"

// maxContentIndexBytes caps what is read of a ZIP's [Content_Types].xml, so a crafted package
// cannot make the api inflate an arbitrary amount of data.
const maxContentIndexBytes = 1 << 20

var (
	sigPNG  = []byte("\x89PNG\r\n\x1a\n")
	sigJPEG = []byte{0xFF, 0xD8, 0xFF}
	sigPDF  = []byte("%PDF-")
	sigZIP  = []byte("PK\x03\x04")
	sigOLE2 = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
	// The directory entry name of the Word stream of a compound file: "WordDocument" in UTF-16LE
	// with its terminator, followed (at offset 64 of the entry) by its length in bytes, 26.
	wordDocumentEntry = []byte("W\x00o\x00r\x00d\x00D\x00o\x00c\x00u\x00m\x00e\x00n\x00t\x00\x00\x00")
)

// DetectProposalType recognizes the type of a proposal file by its content (INS-11) and returns
// its allowed MIME type, or "" when the content is none of them. It never trusts the name or the
// type the uploader declares:
//   - JPG, PNG, GIF, WebP and PDF by the signature the file starts with;
//   - DOCX: a ZIP whose content index declares the main document of Word;
//   - DOC: a compound file (OLE2) with a directory entry for the Word stream;
//   - TXT: content with no binary control bytes anywhere, or that starts with a UTF-16 byte
//     order mark.
func DetectProposalType(r io.ReaderAt, size int64) string {
	head := make([]byte, 512)
	n, _ := r.ReadAt(head, 0)
	head = head[:n]

	switch {
	case bytes.HasPrefix(head, sigJPEG):
		return TypeJPEG
	case bytes.HasPrefix(head, sigPNG):
		return TypePNG
	case bytes.HasPrefix(head, []byte("GIF87a")), bytes.HasPrefix(head, []byte("GIF89a")):
		return TypeGIF
	case len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")):
		return TypeWebP
	case bytes.HasPrefix(head, sigPDF):
		return TypePDF
	case bytes.HasPrefix(head, sigZIP):
		if isWordPackage(r, size) {
			return TypeDOCX
		}
		return ""
	case bytes.HasPrefix(head, sigOLE2):
		if hasWordStream(r, size) {
			return TypeDOC
		}
		return ""
	case bytes.HasPrefix(head, []byte{0xFE, 0xFF}), bytes.HasPrefix(head, []byte{0xFF, 0xFE}):
		return TypeTXT
	}
	if isText(r, size) {
		return TypeTXT
	}
	return ""
}

func isWordPackage(r io.ReaderAt, size int64) bool {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return false
	}
	for _, f := range zr.File {
		if f.Name != "[Content_Types].xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return false
		}
		index, err := io.ReadAll(io.LimitReader(rc, maxContentIndexBytes))
		rc.Close()
		if err != nil {
			return false
		}
		return strings.Contains(string(index), docxMainContentType)
	}
	return false
}

// hasWordStream looks for the directory entry of the Word stream. Directory entries are 128 bytes
// and sectors are 512 or 4096 bytes, so every entry starts at a multiple of 128.
func hasWordStream(r io.ReaderAt, size int64) bool {
	entry := make([]byte, 66)
	for off := int64(512); off+int64(len(entry)) <= size; off += 128 {
		if _, err := r.ReadAt(entry, off); err != nil {
			return false
		}
		if bytes.HasPrefix(entry, wordDocumentEntry) && entry[64] == 26 && entry[65] == 0 {
			return true
		}
	}
	return false
}

// isText reports whether no byte of the content is a binary control byte (the "binary data
// bytes" of the WHATWG MIME Sniffing standard: 0x00-0x08, 0x0B, 0x0E-0x1A, 0x1C-0x1F).
func isText(r io.ReaderAt, size int64) bool {
	buf := make([]byte, 32*1024)
	for off := int64(0); off < size; {
		n, err := r.ReadAt(buf, off)
		for _, b := range buf[:n] {
			if b <= 0x08 || b == 0x0B || (b >= 0x0E && b <= 0x1A) || (b >= 0x1C && b <= 0x1F) {
				return false
			}
		}
		off += int64(n)
		if err != nil {
			return err == io.EOF && off >= size
		}
	}
	return true
}
