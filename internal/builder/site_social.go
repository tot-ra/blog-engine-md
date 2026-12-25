package builder

import (
	"html"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/tot-ra/blog-engine/internal/assets"
)

var (
	excerptEmbedRe     = regexp.MustCompile(`(?is)<iframe\b[^>]*>.*?</iframe\s*>|<video\b[^>]*>.*?</video\s*>|<audio\b[^>]*>.*?</audio\s*>|<object\b[^>]*>.*?</object\s*>`)
	excerptAutolinkRe  = regexp.MustCompile(`<(https?://[^>\s]+)>`)
	excerptTagStartRe  = regexp.MustCompile(`^</?([A-Za-z][A-Za-z0-9-]*)(?:[\s/>]|$)`)
	excerptParagraphRe = regexp.MustCompile(`(?is)<p(?:\s[^>]*)?>(.*?)</p\s*>`)
	// Requires a tag name right after "<", so "a < b" stays text. Quoted attribute
	// values may contain ">".
	excerptTagRe = regexp.MustCompile(`</?[A-Za-z][A-Za-z0-9-]*(?:[\s/](?:"[^"]*"|'[^']*'|[^'">])*)?>`)

	excerptInlineTags = map[string]struct{}{
		"a": {}, "abbr": {}, "b": {}, "br": {}, "cite": {}, "code": {}, "del": {}, "em": {},
		"i": {}, "ins": {}, "kbd": {}, "mark": {}, "q": {}, "s": {}, "small": {}, "span": {},
		"strong": {}, "sub": {}, "sup": {}, "time": {}, "u": {},
	}
)

func (b *SiteBuilder) resolveSocialImageURL(page *Page) string {
	// Event notes are pages rather than blog posts, but they are chronological
	// articles with the same need for a content-specific social card.
	if page != nil && (page.Type == TypeBlog || isLanguageSectionPost(page.URL, "events")) {
		if src := extractFirstImageSrc(page.Content); src != "" {
			if resolved := b.resolveAssetURL(src, page.URL); resolved != "" {
				if optimized := b.resolveProcessedSocialImageURL(src); optimized != "" {
					return optimized
				}
				return resolved
			}
		}
	}
	defaultSrc := strings.TrimSpace(b.config.SEO.DefaultImage)
	if optimized := b.resolveProcessedSocialImageURL(defaultSrc); optimized != "" {
		return optimized
	}
	return b.resolveAssetURL(defaultSrc, page.URL)
}

func (b *SiteBuilder) resolveAssetURL(src, pageURL string) string {
	src = html.UnescapeString(strings.TrimSpace(src))
	if src == "" {
		return ""
	}
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		return src
	}

	baseURL := strings.TrimSpace(b.config.Site.URL)
	if strings.HasPrefix(src, "//") {
		siteURL, err := url.Parse(baseURL)
		if err != nil || siteURL.Scheme == "" {
			return "https:" + src
		}
		return siteURL.Scheme + ":" + src
	}

	if strings.HasPrefix(src, "/") {
		if baseURL == "" {
			return src
		}
		return strings.TrimSuffix(baseURL, "/") + src
	}

	pageAbs := b.absolutePageURL(pageURL)
	base, err := url.Parse(pageAbs)
	if err != nil {
		return src
	}
	ref, err := url.Parse(src)
	if err != nil {
		return src
	}
	return base.ResolveReference(ref).String()
}

func extractFirstImageSrc(htmlContent string) string {
	matches := firstImageSrcRe.FindStringSubmatch(htmlContent)
	if len(matches) > 1 {
		return html.UnescapeString(strings.TrimSpace(matches[1]))
	}
	return ""
}

func (b *SiteBuilder) resolveProcessedSocialImageURL(src string) string {
	if len(b.processedImages) == 0 {
		return ""
	}
	candidates := processedImageLookupCandidates(src)
	if len(candidates) == 0 {
		return ""
	}

	for _, img := range b.processedImages {
		if img == nil {
			continue
		}
		rel := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(img.RelativePath)), "/")
		if rel == "" {
			continue
		}
		base := filepath.Base(rel)
		for _, candidate := range candidates {
			if candidate == rel || candidate == base {
				v := pickSocialImageVariant(img)
				if v == nil || v.FilePath == "" {
					continue
				}
				return b.resolveAssetURL(v.FilePath, "/")
			}
		}
	}
	return ""
}

func pickSocialImageVariant(img *assets.ProcessedImage) *assets.ImageVariant {
	if img == nil || len(img.Variants) == 0 {
		return nil
	}
	for i := range img.Variants {
		if img.Variants[i].Size == "preview" {
			return &img.Variants[i]
		}
	}
	for i := range img.Variants {
		if img.Variants[i].Size == "full" || img.Variants[i].Size == "original" {
			return &img.Variants[i]
		}
	}
	return &img.Variants[0]
}

func processedImageLookupCandidates(src string) []string {
	src = html.UnescapeString(strings.TrimSpace(src))
	if src == "" {
		return nil
	}

	seen := make(map[string]struct{})
	add := func(v string) {
		v = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(v)), "/")
		if v == "" {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
	}
	addVariants := func(v string) {
		cleaned := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(v)), "/")
		add(cleaned)
		if strings.HasPrefix(cleaned, "assets/img/") {
			add(strings.TrimPrefix(cleaned, "assets/img/"))
		}
	}

	addVariants(src)
	if u, err := url.Parse(src); err == nil {
		addVariants(u.Path)
	}
	if decoded, err := url.PathUnescape(src); err == nil {
		addVariants(decoded)
	}

	out := make([]string, 0, len(seen)*2)
	for candidate := range seen {
		out = append(out, candidate)
		out = append(out, filepath.Base(candidate))
	}
	return out
}

func (b *SiteBuilder) metaDescriptionForPage(page *Page) string {
	if page == nil {
		return strings.TrimSpace(b.config.SEO.DefaultDesc)
	}
	if desc := strings.TrimSpace(page.Description); desc != "" {
		return desc
	}
	if excerpt := markdownExcerpt(page.RawContent, 200); excerpt != "" {
		return excerpt
	}
	return strings.TrimSpace(b.config.SEO.DefaultDesc)
}

// markdownExcerpt returns the first visible text of a page as plain text.
//
// WHY: pages often open with an embed, a layout <div> or a comment. Templates escape
// the excerpt, so any markup left here is shown to visitors as literal "<iframe ...".
func markdownExcerpt(raw string, maxRunes int) string {
	if maxRunes <= 0 {
		maxRunes = 200
	}

	raw = htmlCommentRe.ReplaceAllString(raw, "\n")
	raw = htmlHiddenBlockRe.ReplaceAllString(raw, "\n")
	raw = excerptEmbedRe.ReplaceAllString(raw, "\n")

	lines := strings.Split(raw, "\n")
	fence := ""
	fencedText := "" // fallback for pages that contain nothing but a code block
	for i := 0; i < len(lines); i++ {
		s := strings.TrimSpace(lines[i])
		if fence != "" {
			if strings.HasPrefix(s, fence) {
				fence = ""
			} else if fencedText == "" && !strings.HasPrefix(s, "<") {
				fencedText = strings.Join(strings.Fields(s), " ")
			}
			continue
		}
		if strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~") {
			fence = s[:3]
			continue
		}
		s = strings.TrimSpace(strings.TrimLeft(s, ">"))
		if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, "![") {
			continue
		}

		if strings.HasPrefix(s, "- ") || strings.HasPrefix(s, "* ") {
			s = strings.TrimSpace(s[2:])
		}

		if startsHTMLBlock(s) {
			// As in CommonMark, an HTML block lasts until the next blank line.
			start := i
			for i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
				i++
			}
			if text := firstHTMLParagraphText(strings.Join(lines[start:i+1], "\n")); text != "" {
				return truncateExcerpt(text, maxRunes)
			}
			continue
		}

		s = excerptLinkRe.ReplaceAllString(s, "$1")
		s = excerptAutolinkRe.ReplaceAllString(s, "$1")
		s = excerptTagRe.ReplaceAllString(s, "")
		s = strings.ReplaceAll(s, "`", "")
		s = strings.ReplaceAll(s, "**", "")
		s = strings.Join(strings.Fields(s), " ")
		if s != "" {
			return truncateExcerpt(s, maxRunes)
		}
	}

	return truncateExcerpt(fencedText, maxRunes)
}

// startsHTMLBlock reports whether a line opens (or closes) an HTML element that is not
// inline formatting. "<strong>Note</strong> text" is still an ordinary text line.
func startsHTMLBlock(line string) bool {
	m := excerptTagStartRe.FindStringSubmatch(line)
	if m == nil {
		return false
	}
	_, inline := excerptInlineTags[strings.ToLower(m[1])]
	return !inline
}

// firstHTMLParagraphText returns the text of the first non-empty <p> in an HTML block.
// Product and research pages write their lead paragraph this way.
func firstHTMLParagraphText(block string) string {
	for _, m := range excerptParagraphRe.FindAllStringSubmatch(block, -1) {
		text := html.UnescapeString(excerptTagRe.ReplaceAllString(m[1], ""))
		if text = strings.Join(strings.Fields(text), " "); text != "" {
			return text
		}
	}
	return ""
}

func truncateExcerpt(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:maxRunes])) + "..."
}
