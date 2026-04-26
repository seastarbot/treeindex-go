// Package parser provides document parsing for PDF and Markdown files.
//
// The parser extracts text content and structural information from documents,
// converting them into a flat list of sections that can be organized into
// a tree by the indexer.
package parser

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Section represents a parsed section from a document.
type Section struct {
	Title   string // Section heading/title
	Level   int    // Heading level (1-6 for markdown, 0 for ungrouped)
	Content string // Section body text
}

// ParseFile parses a document file and returns its sections.
// Supported formats: .md, .markdown, .pdf
func ParseFile(path string) ([]Section, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".md", ".markdown":
		return parseMarkdown(path)
	case ".pdf":
		return parsePDF(path)
	default:
		return nil, fmt.Errorf("unsupported file format: %s", ext)
	}
}

// --- Markdown Parser ---

var headingRe = regexp.MustCompile(`^(#{1,6})\s+(.+)$`)

func parseMarkdown(path string) ([]Section, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	var sections []Section
	var current *Section
	var buf strings.Builder

	scanner := bufio.NewScanner(f)
	// Increase buffer for large lines
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		matches := headingRe.FindStringSubmatch(line)

		if matches != nil {
			// Save previous section
			if current != nil {
				current.Content = strings.TrimSpace(buf.String())
				sections = append(sections, *current)
				buf.Reset()
			}
			level := len(matches[1]) // number of # characters
			current = &Section{
				Title: strings.TrimSpace(matches[2]),
				Level: level,
			}
		} else {
			buf.WriteString(line)
			buf.WriteString("\n")
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	// Save last section
	if current != nil {
		current.Content = strings.TrimSpace(buf.String())
		sections = append(sections, *current)
	}

	// If no headings found, treat entire content as one section
	if len(sections) == 0 {
		f.Seek(0, 0)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read file: %w", err)
		}
		sections = append(sections, Section{
			Title:   filepath.Base(path),
			Level:   0,
			Content: string(data),
		})
	}

	return sections, nil
}

// --- PDF Parser ---
// This is a minimal PDF text extractor. It works by scanning for text
// operators (Tj, TJ, ') in the content stream. For best results, use
// well-structured PDFs with embedded text (not scanned images).

func parsePDF(path string) ([]Section, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read PDF: %w", err)
	}

	text := extractPDFText(data)
	if text == "" {
		return nil, fmt.Errorf("no text content extracted from PDF (file may be image-based)")
	}

	// Split into sections by double newlines or page breaks
	return textToSections(text, filepath.Base(path)), nil
}

// extractPDFText performs basic PDF text extraction.
// It looks for text objects in the content stream and extracts strings.
func extractPDFText(data []byte) string {
	s := string(data)

	// Find all content streams and extract text from them
	var texts []string

	// Simple approach: find text between BT and ET markers
	// and extract string literals (parenthesized text or hex strings)
	i := 0
	for i < len(s) {
		// Find BT (Begin Text)
		btIdx := strings.Index(s[i:], "BT")
		if btIdx == -1 {
			break
		}
		btIdx += i

		// Find ET (End Text)
		etIdx := strings.Index(s[btIdx:], "ET")
		if etIdx == -1 {
			break
		}
		etIdx += btIdx

		block := s[btIdx:etIdx]
		extracted := extractTextFromBlock(block)
		if extracted != "" {
			texts = append(texts, extracted)
		}

		i = etIdx + 2
	}

	return strings.Join(texts, "\n\n")
}

// extractTextFromBlock extracts text from a PDF text object block.
func extractTextFromBlock(block string) string {
	var texts []string
	i := 0
	for i < len(block) {
		// Look for parenthesized strings: (text)
		if block[i] == '(' {
			j := i + 1
			depth := 1
			for j < len(block) && depth > 0 {
				if block[j] == '\\' && j+1 < len(block) {
					j += 2 // skip escaped char
					continue
				}
				if block[j] == '(' {
					depth++
				} else if block[j] == ')' {
					depth--
				}
				j++
			}
			if depth == 0 {
				text := block[i+1 : j-1]
				// Unescape common PDF escape sequences
				text = strings.ReplaceAll(text, "\\n", "\n")
				text = strings.ReplaceAll(text, "\\r", "\n")
				text = strings.ReplaceAll(text, "\\t", "\t")
				text = strings.ReplaceAll(text, "\\", "")
				texts = append(texts, text)
				i = j
				continue
			}
		}
		// Look for hex strings: <hex>
		if block[i] == '<' && i+1 < len(block) && block[i+1] != '<' {
			j := strings.Index(block[i:], ">")
			if j != -1 {
				hexStr := block[i+1 : i+j]
				decoded := hexToString(hexStr)
				if decoded != "" {
					texts = append(texts, decoded)
				}
				i += j + 1
				continue
			}
		}
		i++
	}
	return strings.Join(texts, " ")
}

// hexToString converts a hex string from PDF to a regular string.
func hexToString(hex string) string {
	var sb strings.Builder
	hex = strings.ReplaceAll(hex, " ", "")
	for i := 0; i+1 < len(hex); i += 2 {
		var b byte
		for _, c := range hex[i : i+2] {
			b *= 16
			switch {
			case c >= '0' && c <= '9':
				b += byte(c - '0')
			case c >= 'a' && c <= 'f':
				b += byte(c-'a') + 10
			case c >= 'A' && c <= 'F':
				b += byte(c-'A') + 10
			}
		}
		if b >= 32 && b < 127 {
			sb.WriteByte(b)
		}
	}
	return sb.String()
}

// textToSections converts raw text into sections.
// It tries to detect natural section breaks from the text content.
func textToSections(text, filename string) []Section {
	// Split by double newlines to find potential sections
	blocks := regexp.MustCompile(`\n{2,}`).Split(text, -1)

	var sections []Section
	for _, block := range blocks {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		lines := strings.SplitN(block, "\n", 2)
		title := lines[0]
		content := ""
		if len(lines) > 1 {
			content = lines[1]
		}

		// Detect heading-like first lines (ALL CAPS, or ending with colon)
		level := 1
		if isHeadingLike(title) {
			level = 1
		} else {
			// If no clear heading, use filename as title
			title = filename
			content = block
		}

		sections = append(sections, Section{
			Title:   title,
			Level:   level,
			Content: content,
		})
	}

	if len(sections) == 0 {
		sections = append(sections, Section{
			Title: filename,
			Level: 0,
			Content: text,
		})
	}

	return sections
}

func isHeadingLike(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" {
		return false
	}
	// ALL CAPS
	if line == strings.ToUpper(line) && len(line) > 3 {
		return true
	}
	// Ends with colon
	if strings.HasSuffix(line, ":") {
		return true
	}
	// Short line (< 80 chars) with no lowercase
	if len(line) < 80 && line == strings.ToUpper(line) {
		return true
	}
	return false
}
