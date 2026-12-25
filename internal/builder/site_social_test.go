package builder

import (
	"testing"

	"github.com/tot-ra/blog-engine/internal/assets"
	"github.com/tot-ra/blog-engine/internal/config"
)

func TestExtractFirstImageSrc(t *testing.T) {
	html := `<p>Intro</p><img alt="a" src="/assets/img/one.webp"><img src="/assets/img/two.webp">`
	got := extractFirstImageSrc(html)
	if got != "/assets/img/one.webp" {
		t.Fatalf("expected first image src, got %q", got)
	}
}

func TestResolveAssetURL_Relative(t *testing.T) {
	b := &SiteBuilder{
		config: &config.SiteConfig{
			Site: config.Site{
				URL: "https://kurapov.ee",
			},
		},
	}

	got := b.resolveAssetURL("img/cover.webp", "/ru/blog/post/")
	want := "https://kurapov.ee/ru/blog/post/img/cover.webp"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestResolveSocialImageURL_UsesBlogAndEventFirstImageFallbackDefault(t *testing.T) {
	b := &SiteBuilder{
		config: &config.SiteConfig{
			Site: config.Site{
				URL: "https://kurapov.ee",
			},
			SEO: config.SEOConfig{
				DefaultImage: "/assets/img/fallback.png",
			},
		},
	}

	post := &Page{
		Type:    TypeBlog,
		URL:     "/ru/blog/post/",
		Content: `<p>x</p><img src="img/cover.webp">`,
	}
	if got := b.resolveSocialImageURL(post); got != "https://kurapov.ee/ru/blog/post/img/cover.webp" {
		t.Fatalf("expected blog first image, got %q", got)
	}

	event := &Page{
		Type:    TypePage,
		URL:     "/ru/events/campervan-festival/",
		Content: `<p>x</p><img src="/ru/events/img/campervan/festival-sign.jpg">`,
	}
	if got := b.resolveSocialImageURL(event); got != "https://kurapov.ee/ru/events/img/campervan/festival-sign.jpg" {
		t.Fatalf("expected event first image, got %q", got)
	}

	doc := &Page{
		Type:    TypeDoc,
		URL:     "/ru/docs/about/",
		Content: `<img src="img/doc.webp">`,
	}
	if got := b.resolveSocialImageURL(doc); got != "https://kurapov.ee/assets/img/fallback.png" {
		t.Fatalf("expected fallback image, got %q", got)
	}
}

func TestResolveSocialImageURL_UsesOptimizedDefaultImageVariant(t *testing.T) {
	b := &SiteBuilder{
		config: &config.SiteConfig{
			Site: config.Site{
				URL: "https://kurapov.ee",
			},
			SEO: config.SEOConfig{
				DefaultImage: "/assets/img/preview-banner.png",
			},
		},
		processedImages: []*assets.ProcessedImage{
			{
				RelativePath: "preview-banner.png",
				Variants: []assets.ImageVariant{
					{Size: "thumbnail", FilePath: "/assets/img/preview-banner-thumbnail.webp"},
					{Size: "preview", FilePath: "/assets/img/preview-banner-preview.webp"},
					{Size: "full", FilePath: "/assets/img/preview-banner-full.webp"},
				},
			},
		},
	}

	page := &Page{Type: TypePage, URL: "/ru/"}
	got := b.resolveSocialImageURL(page)
	want := "https://kurapov.ee/assets/img/preview-banner-preview.webp"
	if got != want {
		t.Fatalf("expected optimized social image path %q, got %q", want, got)
	}
}

func TestProcessedImageLookupCandidates_PreservesAssetsImgPath(t *testing.T) {
	candidates := processedImageLookupCandidates("/assets/img/example-card.webp")
	foundFull := false
	foundTrimmed := false
	for _, candidate := range candidates {
		if candidate == "assets/img/example-card.webp" {
			foundFull = true
		}
		if candidate == "example-card.webp" {
			foundTrimmed = true
		}
	}
	if !foundFull || !foundTrimmed {
		t.Fatalf("expected full and trimmed asset candidates, got %#v", candidates)
	}
}

func TestResolveSocialImageURL_BlogRelativeParentPathUsesProcessedVariant(t *testing.T) {
	b := &SiteBuilder{
		config: &config.SiteConfig{
			Site: config.Site{
				URL: "https://kurapov.ee",
			},
			SEO: config.SEOConfig{
				DefaultImage: "/assets/img/preview-banner.png",
			},
		},
		processedImages: []*assets.ProcessedImage{
			{
				RelativePath: "ru/blog/img/plow-and-tractor.jpg",
				Variants: []assets.ImageVariant{
					{Size: "preview", FilePath: "/assets/img/ru/blog/img/plow-and-tractor-preview.webp"},
					{Size: "full", FilePath: "/assets/img/ru/blog/img/plow-and-tractor-full.webp"},
				},
			},
		},
	}

	post := &Page{
		Type:    TypeBlog,
		URL:     "/ru/blog/управление/pochemu-layv-koding-plohoy-sposob-proverki-znaniy/",
		Content: `<p>x</p><img src="../img/plow-and-tractor.jpg">`,
	}
	got := b.resolveSocialImageURL(post)
	want := "https://kurapov.ee/assets/img/ru/blog/img/plow-and-tractor-preview.webp"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestMetaDescriptionForPage_FallsBackToExcerpt(t *testing.T) {
	b := &SiteBuilder{
		config: &config.SiteConfig{
			SEO: config.SEOConfig{
				DefaultDesc: "Site default description",
			},
		},
	}

	page := &Page{
		Description: "",
		RawContent: `
# Heading

![img](x.png)

This is the first meaningful line that should be used as meta description.
`,
	}

	got := b.metaDescriptionForPage(page)
	want := "This is the first meaningful line that should be used as meta description."
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestMarkdownExcerpt(t *testing.T) {
	const iframe = `<iframe width="100%" src="https://www.youtube.com/embed/x" title="a > b" allowfullscreen></iframe>`
	tests := []struct{ name, raw, want string }{
		{"iframe then heading and text", iframe + "\n\n#### Why\n\nReal text.", "Real text."},
		{"text right after iframe", iframe + "\nReal text.", "Real text."},
		{"multi-line iframe", "<iframe\n  width=\"100%\"\n\n  src=\"x\">\n</iframe>\n\nReal text.", "Real text."},
		{"only an iframe", iframe, ""},
		{"JSX div around an image", "<div style={{ height:150, overflow:\"hidden\" }}><div style={{ marginTop: \"-10%\" }}>\n![](img/a.jpg)\n</div></div>\n\nReal text.", "Real text."},
		{"text inside a skipped div", "<div>\nnot markdown\n</div>\n\nReal text.", "Real text."},
		{"multi-line comment", "<!-- one\n\ntwo -->\n\nReal text.", "Real text."},
		{"style and script", "<style>\n.a { color: red; }\n\n.b { top: 0; }\n</style>\n<script>\nlet a = 1;\n</script>\nReal text.", "Real text."},
		{"HTML lead paragraph", "<p class=\"lead\">💡 <strong>Observer</strong> is a <a href=\"/x\">camera</a> &amp; more.</p>\n\nSee docs.", "💡 Observer is a camera & more."},
		{"paragraph nested in HTML", "<div class=\"page\">\n  <section>\n    <h2>Title</h2>\n    <p>Lead\n    text.</p>\n  </section>\n</div>", "Lead text."},
		{"empty HTML paragraph", "<p><img src=\"a.png\"></p>\n\nReal text.", "Real text."},
		{"line starting with inline tag", "<strong>Note</strong> this <br/>works.", "Note this works."},
		{"code fence", "```html\n<p>code</p>\n```\n\nReal text.", "Real text."},
		{"only a code fence", "```\nThanks for applying.\n```", "Thanks for applying."},
		{"list item", "- First item\n- Second", "First item"},
		{"blockquote and bold", "> **Hard** work", "Hard work"},
		{"less-than signs are text", "Keep humidity < 60% and a <b", "Keep humidity < 60% and a <b"},
		{"autolink", "See <https://gratheon.com> now", "See https://gratheon.com now"},
		{"link and code", "Use [the `api`](https://x.y) here", "Use the api here"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := markdownExcerpt(tt.raw, 200); got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestMarkdownExcerpt_TruncatesByRunes(t *testing.T) {
	for _, raw := range []string{"пчёлы летят", "<p>пчёлы летят</p>"} {
		if got := markdownExcerpt(raw, 5); got != "пчёлы..." {
			t.Fatalf("unexpected truncation of %q: %q", raw, got)
		}
	}
}

func TestMetaDescriptionForPage_EmbedOnlyPageUsesDefault(t *testing.T) {
	b := &SiteBuilder{config: &config.SiteConfig{SEO: config.SEOConfig{DefaultDesc: "Site default description"}}}
	got := b.metaDescriptionForPage(&Page{RawContent: `<iframe src="https://example.com"></iframe>`})
	if got != "Site default description" {
		t.Fatalf("expected default description, got %q", got)
	}
}
