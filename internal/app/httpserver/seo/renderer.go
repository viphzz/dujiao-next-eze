package seo

import (
	"bytes"
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/constants"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	contentapp "github.com/dujiao-next/internal/modules/content/application"
	"github.com/dujiao-next/internal/web"
	"github.com/gin-gonic/gin"
)

var (
	htmlTagPattern    = regexp.MustCompile(`<[^>]+>`)
	whitespacePattern = regexp.MustCompile(`\s+`)
	htmlLangPattern   = regexp.MustCompile(`<html\s+lang="[^"]*"`)
)

type SemanticLink struct {
	Label string
	Href  string
}

type SemanticSection struct {
	Heading string
	Links   []SemanticLink
}

type SemanticShell struct {
	Breadcrumbs []SemanticLink
	Title       string
	Extra       string
	Description string
	Sections    []SemanticSection
}

type PageMeta struct {
	Lang        string
	Title       string
	Description string
	Keywords    string
	Canonical   string
	OGType      string
	Image       string
	Robots      string
	BodyHTML    string
	JSONLD      map[string]interface{}
	JSONLDList  []map[string]interface{}
}

// NewUserSEOHook 为 user SPA 的 index.html 注入实时动态 SEO 元数据与基础语义摘要，
// 解决纯客户端 SPA 初始 HTML 标题/描述为空、未命中页面 Soft 404 及首屏缺少内链图的问题。
func NewUserSEOHook(c *container.Container) web.UserIndexHook {
	if c == nil {
		return nil
	}
	return func(ctx *gin.Context, baseHTML []byte) []byte {
		if ctx == nil || ctx.Request == nil || ctx.Request.URL == nil {
			return baseHTML
		}
		reqPath := strings.TrimSpace(ctx.Request.URL.Path)
		if reqPath == "" {
			reqPath = "/"
		}
		// 仅对前端页面路由注入，静态文件扩展名直接跳过
		if strings.Contains(reqPath, ".") && !strings.HasSuffix(reqPath, ".html") {
			return baseHTML
		}

		locale := detectPreferredLocale(ctx)
		baseURL := resolveSEOBaseURL(ctx, c)
		brandName, homeSEOTitle, siteDesc, siteKeywords, siteCurrency, siteLogo := readSiteSEOInfo(c, locale)

		meta := buildPageSEOMeta(
			ctx, c, reqPath, baseURL, locale,
			brandName, homeSEOTitle, siteDesc, siteKeywords, siteCurrency, siteLogo,
		)
		return ApplySEOMetaToHTML(baseHTML, meta)
	}
}

func buildPageSEOMeta(
	ctx *gin.Context,
	c *container.Container,
	reqPath, baseURL, locale, brandName, homeSEOTitle, siteDesc, siteKeywords, siteCurrency, siteLogo string,
) PageMeta {
	displayBrand := strings.TrimSpace(brandName)
	if displayBrand == "" {
		displayBrand = homeSEOTitle
	}
	homeTitle := strings.TrimSpace(homeSEOTitle)
	if homeTitle == "" {
		homeTitle = displayBrand
	}

	meta := PageMeta{
		Lang:        locale,
		Title:       homeTitle,
		Description: siteDesc,
		Keywords:    siteKeywords,
		Canonical:   joinCanonicalURL(baseURL, reqPath),
		OGType:      "website",
		Robots:      "index, follow",
	}

	switch {
	case reqPath == "/" || reqPath == "/index.html":
		meta.Canonical = joinCanonicalURL(baseURL, "/")
		meta.Title = homeTitle
		meta.BodyHTML = RenderSemanticShell(SemanticShell{
			Title:       homeTitle,
			Description: siteDesc,
			Sections:    collectCatalogOverviewSections(ctx.Request.Context(), c, locale, 16, 24, 10),
		})
		meta.JSONLDList = buildHomeJSONLD(baseURL, displayBrand, homeTitle, siteDesc, siteLogo)

	case reqPath == "/products":
		pageTitle := localizedLabel(locale, "全部商品", "全部商品", "All Products")
		meta.Title = joinSEOTitle(pageTitle, displayBrand)
		meta.BodyHTML = RenderSemanticShell(SemanticShell{
			Breadcrumbs: []SemanticLink{
				{Label: localizedLabel(locale, "首页", "首頁", "Home"), Href: "/"},
				{Label: pageTitle},
			},
			Title:       meta.Title,
			Description: siteDesc,
			Sections:    collectCatalogOverviewSections(ctx.Request.Context(), c, locale, 16, 24, 6),
		})
		meta.JSONLDList = []map[string]interface{}{
			buildCollectionPageJSONLD(meta.Title, meta.Description, meta.Canonical),
		}

	case reqPath == "/blog":
		pageTitle := localizedLabel(locale, "博客教程与指南", "部落格教學與指南", "Blog & Guides")
		meta.Title = joinSEOTitle(pageTitle, displayBrand)
		if siteDesc == "" {
			meta.Description = localizedLabel(locale, "账号使用教程、登录配置指引、2FA验证教程与常见问题排查。", "帳號使用教學、登入設定指引、2FA 驗證教學與常見問題排查。", "Account tutorials, setup guides, 2FA verification and troubleshooting.")
		}
		meta.BodyHTML = RenderSemanticShell(SemanticShell{
			Breadcrumbs: []SemanticLink{
				{Label: localizedLabel(locale, "首页", "首頁", "Home"), Href: "/"},
				{Label: pageTitle},
			},
			Title:       meta.Title,
			Description: meta.Description,
			Sections:    collectBlogListSections(ctx.Request.Context(), c, locale),
		})

	case reqPath == "/notice":
		pageTitle := localizedLabel(locale, "站点公告", "站點公告", "Notices")
		meta.Title = joinSEOTitle(pageTitle, displayBrand)
		meta.BodyHTML = RenderSemanticShell(SemanticShell{
			Breadcrumbs: []SemanticLink{
				{Label: localizedLabel(locale, "首页", "首頁", "Home"), Href: "/"},
				{Label: pageTitle},
			},
			Title:       meta.Title,
			Description: siteDesc,
			Sections:    collectOverviewNavSection(locale),
		})

	case reqPath == "/about":
		pageTitle := localizedLabel(locale, "关于我们", "關於我們", "About Us")
		meta.Title = joinSEOTitle(pageTitle, displayBrand)
		meta.BodyHTML = RenderSemanticShell(SemanticShell{
			Breadcrumbs: []SemanticLink{
				{Label: localizedLabel(locale, "首页", "首頁", "Home"), Href: "/"},
				{Label: pageTitle},
			},
			Title:       meta.Title,
			Description: siteDesc,
			Sections:    collectOverviewNavSection(locale),
		})

	case reqPath == "/terms":
		pageTitle := localizedLabel(locale, "服务条款", "服務條款", "Terms of Service")
		meta.Title = joinSEOTitle(pageTitle, displayBrand)
		meta.BodyHTML = RenderSemanticShell(SemanticShell{
			Breadcrumbs: []SemanticLink{
				{Label: localizedLabel(locale, "首页", "首頁", "Home"), Href: "/"},
				{Label: pageTitle},
			},
			Title:       meta.Title,
			Description: siteDesc,
		})

	case reqPath == "/privacy":
		pageTitle := localizedLabel(locale, "隐私政策", "隱私權政策", "Privacy Policy")
		meta.Title = joinSEOTitle(pageTitle, displayBrand)
		meta.BodyHTML = RenderSemanticShell(SemanticShell{
			Breadcrumbs: []SemanticLink{
				{Label: localizedLabel(locale, "首页", "首頁", "Home"), Href: "/"},
				{Label: pageTitle},
			},
			Title:       meta.Title,
			Description: siteDesc,
		})

	case strings.HasPrefix(reqPath, "/categories/"):
		slug := strings.Trim(strings.TrimPrefix(reqPath, "/categories/"), "/")
		if slug == "" || strings.Contains(slug, "/") || c.CategoryService == nil {
			markNotFound(ctx, &meta, locale, displayBrand)
			return meta
		}
		categories, err := c.CategoryService.ListActive()
		if err != nil {
			markNotFound(ctx, &meta, locale, displayBrand)
			return meta
		}
		var matchedCatID uint
		var catName string
		for _, cat := range categories {
			if cat.Slug == slug {
				matchedCatID = cat.ID
				catName = pickLocalizedMapText(cat.NameJSON, locale)
				if catName == "" {
					catName = cat.Slug
				}
				break
			}
		}
		if matchedCatID == 0 {
			markNotFound(ctx, &meta, locale, displayBrand)
			return meta
		}
		meta.Title = joinSEOTitle(catName, displayBrand)
		meta.Description = buildCategoryDescription(locale, displayBrand, catName)
		meta.BodyHTML = RenderSemanticShell(SemanticShell{
			Breadcrumbs: []SemanticLink{
				{Label: localizedLabel(locale, "首页", "首頁", "Home"), Href: "/"},
				{Label: localizedLabel(locale, "全部商品", "全部商品", "Products"), Href: "/products"},
				{Label: catName},
			},
			Title:       catName,
			Description: meta.Description,
			Sections:    collectCategoryProductSections(c, locale, matchedCatID, catName),
		})
		meta.JSONLDList = []map[string]interface{}{
			buildCollectionPageJSONLD(meta.Title, meta.Description, meta.Canonical),
			buildBreadcrumbJSONLD(baseURL, []SemanticLink{
				{Label: localizedLabel(locale, "首页", "首頁", "Home"), Href: "/"},
				{Label: localizedLabel(locale, "全部商品", "全部商品", "Products"), Href: "/products"},
				{Label: catName, Href: "/categories/" + url.PathEscape(slug)},
			}),
		}

	case strings.HasPrefix(reqPath, "/products/"):
		slug := strings.Trim(strings.TrimPrefix(reqPath, "/products/"), "/")
		if slug == "" || strings.Contains(slug, "/") || c.ProductReadService == nil {
			markNotFound(ctx, &meta, locale, displayBrand)
			return meta
		}
		product, err := c.ProductReadService.GetPublicBySlug(slug)
		if err != nil || product == nil {
			markNotFound(ctx, &meta, locale, displayBrand)
			return meta
		}
		title := pickLocalizedMapText(product.TitleJSON, locale)
		if title == "" {
			title = slug
		}
		seoDesc := pickLocalizedMapText(extractNestedMap(product.SeoMetaJSON, "description"), locale)
		if seoDesc == "" {
			seoDesc = pickLocalizedMapText(product.DescriptionJSON, locale)
		}
		if seoDesc == "" {
			seoDesc = truncatePlainText(pickLocalizedMapText(product.ContentJSON, locale), 160)
		}
		seoKW := pickLocalizedMapText(extractNestedMap(product.SeoMetaJSON, "keywords"), locale)
		if seoKW != "" {
			meta.Keywords = seoKW
		}
		meta.Title = joinSEOTitle(title, displayBrand)
		if seoDesc != "" {
			meta.Description = seoDesc
		}
		meta.OGType = "product"
		if len(product.Images) > 0 {
			meta.Image = resolveAbsoluteAssetURL(baseURL, product.Images[0])
		}
		priceText := product.PriceAmount.String()
		catName := pickLocalizedMapText(product.Category.NameJSON, locale)
		breadcrumbs := []SemanticLink{
			{Label: localizedLabel(locale, "首页", "首頁", "Home"), Href: "/"},
		}
		if product.Category.Slug != "" && catName != "" {
			breadcrumbs = append(breadcrumbs, SemanticLink{
				Label: catName,
				Href:  "/categories/" + url.PathEscape(product.Category.Slug),
			})
		}
		breadcrumbs = append(breadcrumbs, SemanticLink{Label: title, Href: "/products/" + url.PathEscape(slug)})

		sections := collectProductRelatedSections(ctx.Request.Context(), c, locale, product)
		meta.BodyHTML = RenderSemanticShell(SemanticShell{
			Breadcrumbs: breadcrumbs[:len(breadcrumbs)-1],
			Title:       title,
			Extra:       priceText + " " + siteCurrency,
			Description: meta.Description,
			Sections:    sections,
		})

		productLD := map[string]interface{}{
			"@context":    "https://schema.org",
			"@type":       "Product",
			"name":        title,
			"description": meta.Description,
			"url":         meta.Canonical,
			"sku":         product.Slug,
			"offers": map[string]interface{}{
				"@type":         "Offer",
				"url":           meta.Canonical,
				"price":         priceText,
				"priceCurrency": siteCurrency,
				"availability":  resolveProductAvailabilitySchema(product),
			},
		}
		if displayBrand != "" {
			productLD["brand"] = map[string]interface{}{
				"@type": "Brand",
				"name":  displayBrand,
			}
		}
		if catName != "" {
			productLD["category"] = catName
		}
		if meta.Image != "" {
			productLD["image"] = meta.Image
		}
		meta.JSONLDList = []map[string]interface{}{
			productLD,
			buildBreadcrumbJSONLD(baseURL, breadcrumbs),
		}

	case strings.HasPrefix(reqPath, "/blog/"):
		slug := strings.Trim(strings.TrimPrefix(reqPath, "/blog/"), "/")
		if slug == "" || strings.Contains(slug, "/") || c.ContentPostService == nil {
			markNotFound(ctx, &meta, locale, displayBrand)
			return meta
		}
		post, err := c.ContentPostService.GetPublicBySlug(ctx.Request.Context(), slug)
		if err != nil || post == nil {
			markNotFound(ctx, &meta, locale, displayBrand)
			return meta
		}
		title := pickLocalizedMapText(post.TitleJSON, locale)
		if title == "" {
			title = slug
		}
		summary := pickLocalizedMapText(post.SummaryJSON, locale)
		if summary == "" {
			summary = truncatePlainText(pickLocalizedMapText(post.ContentJSON, locale), 160)
		}
		meta.Title = joinSEOTitle(title, displayBrand)
		if summary != "" {
			meta.Description = summary
		}
		if strings.EqualFold(strings.TrimSpace(post.Type), constants.PostTypeNotice) {
			meta.Robots = "noindex, follow"
		}
		meta.OGType = "article"
		if post.Thumbnail != "" {
			meta.Image = resolveAbsoluteAssetURL(baseURL, post.Thumbnail)
		}

		parentLink := SemanticLink{
			Label: localizedLabel(locale, "博客教程", "部落格教學", "Blog"),
			Href:  "/blog",
		}
		if strings.EqualFold(strings.TrimSpace(post.Type), constants.PostTypeNotice) {
			parentLink = SemanticLink{
				Label: localizedLabel(locale, "站点公告", "站點公告", "Notices"),
				Href:  "/notice",
			}
		}
		breadcrumbs := []SemanticLink{
			{Label: localizedLabel(locale, "首页", "首頁", "Home"), Href: "/"},
			parentLink,
			{Label: title, Href: "/blog/" + url.PathEscape(slug)},
		}

		meta.BodyHTML = RenderSemanticShell(SemanticShell{
			Breadcrumbs: breadcrumbs[:len(breadcrumbs)-1],
			Title:       title,
			Description: meta.Description,
			Sections:    collectPostRelatedSections(ctx.Request.Context(), c, locale, post.ID),
		})

		pubTime := post.CreatedAt
		if post.PublishedAt != nil {
			pubTime = *post.PublishedAt
		}
		isoDate := pubTime.UTC().Format("2006-01-02T15:04:05Z")
		articleLD := map[string]interface{}{
			"@context":         "https://schema.org",
			"@type":            "Article",
			"headline":         title,
			"description":      meta.Description,
			"url":              meta.Canonical,
			"mainEntityOfPage": meta.Canonical,
			"datePublished":    isoDate,
			"dateModified":     isoDate,
		}
		if displayBrand != "" {
			org := map[string]interface{}{
				"@type": "Organization",
				"name":  displayBrand,
			}
			if siteLogo != "" {
				org["logo"] = resolveAbsoluteAssetURL(baseURL, siteLogo)
			}
			articleLD["author"] = map[string]interface{}{"@type": "Organization", "name": displayBrand}
			articleLD["publisher"] = org
		}
		if meta.Image != "" {
			articleLD["image"] = meta.Image
		}
		meta.JSONLDList = []map[string]interface{}{
			articleLD,
			buildBreadcrumbJSONLD(baseURL, breadcrumbs),
		}

	case isFunctionalNoIndexPath(reqPath):
		meta.Robots = "noindex, nofollow"
		meta.Canonical = ""

	default:
		markNotFound(ctx, &meta, locale, displayBrand)
	}

	return meta
}

func isFunctionalNoIndexPath(reqPath string) bool {
	exact := []string{"/cart", "/checkout", "/pay", "/me", "/reseller", "/guest/orders"}
	for _, p := range exact {
		if reqPath == p {
			return true
		}
	}
	prefixes := []string{"/me/", "/reseller/", "/orders/", "/recharge-orders/", "/guest/orders/", "/auth/"}
	for _, prefix := range prefixes {
		if strings.HasPrefix(reqPath, prefix) {
			return true
		}
	}
	return false
}

func markNotFound(ctx *gin.Context, meta *PageMeta, locale, brandName string) {
	web.SetUserIndexStatus(ctx, http.StatusNotFound)
	if meta == nil {
		return
	}
	meta.Robots = "noindex, nofollow"
	meta.Canonical = ""
	meta.Title = joinSEOTitle(localizedLabel(locale, "页面不存在", "頁面不存在", "Page Not Found"), brandName)
	meta.BodyHTML = ""
	meta.JSONLD = nil
	meta.JSONLDList = nil
}

// ApplySEOMetaToHTML 将动态生成的 SEO 元数据与语义摘要注入基础 index.html。
func ApplySEOMetaToHTML(baseHTML []byte, meta PageMeta) []byte {
	out := string(baseHTML)
	if meta.Lang != "" {
		out = htmlLangPattern.ReplaceAllString(out, `<html lang="`+html.EscapeString(meta.Lang)+`"`)
	}
	if meta.Title != "" {
		escapedTitle := html.EscapeString(meta.Title)
		if strings.Contains(out, "<title></title>") {
			out = strings.Replace(out, "<title></title>", "<title>"+escapedTitle+"</title>", 1)
		}
	}

	var headTags strings.Builder
	if meta.Robots != "" {
		headTags.WriteString("\n  <meta name=\"robots\" content=\"")
		headTags.WriteString(html.EscapeString(meta.Robots))
		headTags.WriteString("\" />")
	}
	if meta.Description != "" {
		headTags.WriteString("\n  <meta name=\"description\" content=\"")
		headTags.WriteString(html.EscapeString(meta.Description))
		headTags.WriteString("\" />")
	}
	if meta.Keywords != "" {
		headTags.WriteString("\n  <meta name=\"keywords\" content=\"")
		headTags.WriteString(html.EscapeString(meta.Keywords))
		headTags.WriteString("\" />")
	}
	if meta.Canonical != "" {
		headTags.WriteString("\n  <link rel=\"canonical\" href=\"")
		headTags.WriteString(html.EscapeString(meta.Canonical))
		headTags.WriteString("\" />")
		headTags.WriteString("\n  <meta property=\"og:url\" content=\"")
		headTags.WriteString(html.EscapeString(meta.Canonical))
		headTags.WriteString("\" />")
	}
	if meta.OGType != "" {
		headTags.WriteString("\n  <meta property=\"og:type\" content=\"")
		headTags.WriteString(html.EscapeString(meta.OGType))
		headTags.WriteString("\" />")
	}
	if meta.Title != "" {
		headTags.WriteString("\n  <meta property=\"og:title\" content=\"")
		headTags.WriteString(html.EscapeString(meta.Title))
		headTags.WriteString("\" />")
		headTags.WriteString("\n  <meta name=\"twitter:title\" content=\"")
		headTags.WriteString(html.EscapeString(meta.Title))
		headTags.WriteString("\" />")
	}
	if meta.Description != "" {
		headTags.WriteString("\n  <meta property=\"og:description\" content=\"")
		headTags.WriteString(html.EscapeString(meta.Description))
		headTags.WriteString("\" />")
		headTags.WriteString("\n  <meta name=\"twitter:description\" content=\"")
		headTags.WriteString(html.EscapeString(meta.Description))
		headTags.WriteString("\" />")
	}
	if meta.Image != "" {
		headTags.WriteString("\n  <meta property=\"og:image\" content=\"")
		headTags.WriteString(html.EscapeString(meta.Image))
		headTags.WriteString("\" />")
		headTags.WriteString("\n  <meta name=\"twitter:image\" content=\"")
		headTags.WriteString(html.EscapeString(meta.Image))
		headTags.WriteString("\" />")
		headTags.WriteString("\n  <meta name=\"twitter:card\" content=\"summary_large_image\" />")
	} else {
		headTags.WriteString("\n  <meta name=\"twitter:card\" content=\"summary\" />")
	}

	writeJSONLD := func(ld map[string]interface{}) {
		if len(ld) == 0 {
			return
		}
		if rawJSON, err := json.Marshal(ld); err == nil {
			headTags.WriteString("\n  <script type=\"application/ld+json\">")
			headTags.Write(rawJSON)
			headTags.WriteString("</script>")
		}
	}
	writeJSONLD(meta.JSONLD)
	for _, ld := range meta.JSONLDList {
		writeJSONLD(ld)
	}

	if headTags.Len() > 0 {
		out = strings.Replace(out, "</head>", headTags.String()+"\n</head>", 1)
	}
	if meta.BodyHTML != "" {
		out = strings.Replace(out, `<div id="app"></div>`, `<div id="app">`+meta.BodyHTML+`</div>`, 1)
	}
	return bytes.ToValidUTF8([]byte(out), nil)
}

// RenderSemanticSummary 生成供非 JS 爬虫与社交预览抓取的基础语义 HTML。
func RenderSemanticSummary(title, description, extra string) string {
	return RenderSemanticShell(SemanticShell{
		Title:       title,
		Description: description,
		Extra:       extra,
	})
}

// RenderSemanticShell 生成带有真实内链导航的语义化预渲染骨架；Vue 挂载后会自动接管 #app。
func RenderSemanticShell(shell SemanticShell) string {
	var b strings.Builder
	b.WriteString(`<main style="max-width:960px;margin:0 auto;padding:24px 16px;font-family:system-ui,-apple-system,sans-serif;color:#111827;background:#ffffff;line-height:1.6">`)
	if len(shell.Breadcrumbs) > 0 {
		b.WriteString(`<nav aria-label="Breadcrumb" style="font-size:13px;color:#6b7280;margin-bottom:12px">`)
		for i, item := range shell.Breadcrumbs {
			if i > 0 {
				b.WriteString(` / `)
			}
			if item.Href != "" {
				b.WriteString(`<a href="`)
				b.WriteString(html.EscapeString(item.Href))
				b.WriteString(`" style="color:#4b5563;text-decoration:none">`)
				b.WriteString(html.EscapeString(item.Label))
				b.WriteString(`</a>`)
			} else {
				b.WriteString(html.EscapeString(item.Label))
			}
		}
		b.WriteString(`</nav>`)
	}
	b.WriteString(`<article>`)
	if shell.Title != "" {
		b.WriteString(`<h1 style="font-size:24px;font-weight:700;margin:0 0 8px">`)
		b.WriteString(html.EscapeString(shell.Title))
		b.WriteString(`</h1>`)
	}
	if shell.Extra != "" {
		b.WriteString(`<p style="font-size:16px;font-weight:600;margin:0 0 8px">`)
		b.WriteString(html.EscapeString(shell.Extra))
		b.WriteString(`</p>`)
	}
	if shell.Description != "" {
		b.WriteString(`<p style="font-size:14px;color:#4b5563;margin:0 0 16px">`)
		b.WriteString(html.EscapeString(shell.Description))
		b.WriteString(`</p>`)
	}
	b.WriteString(`</article>`)
	for _, sec := range shell.Sections {
		if len(sec.Links) == 0 {
			continue
		}
		b.WriteString(`<section style="margin-top:20px;padding-top:16px;border-top:1px solid #e5e7eb">`)
		if sec.Heading != "" {
			b.WriteString(`<h2 style="font-size:15px;font-weight:600;margin:0 0 10px">`)
			b.WriteString(html.EscapeString(sec.Heading))
			b.WriteString(`</h2>`)
		}
		b.WriteString(`<nav><ul style="list-style:none;padding:0;margin:0;display:flex;flex-wrap:wrap;gap:8px 16px;font-size:14px">`)
		for _, link := range sec.Links {
			if link.Href == "" || link.Label == "" {
				continue
			}
			b.WriteString(`<li><a href="`)
			b.WriteString(html.EscapeString(link.Href))
			b.WriteString(`" style="color:#1f2937;text-decoration:none">`)
			b.WriteString(html.EscapeString(link.Label))
			b.WriteString(`</a></li>`)
		}
		b.WriteString(`</ul></nav></section>`)
	}
	b.WriteString(`</main>`)
	return b.String()
}

func collectOverviewNavSection(locale string) []SemanticSection {
	return []SemanticSection{{
		Heading: localizedLabel(locale, "快速导航", "快速導航", "Navigation"),
		Links: []SemanticLink{
			{Label: localizedLabel(locale, "全部商品", "全部商品", "All Products"), Href: "/products"},
			{Label: localizedLabel(locale, "博客教程", "部落格教學", "Blog & Guides"), Href: "/blog"},
			{Label: localizedLabel(locale, "站点公告", "站點公告", "Notices"), Href: "/notice"},
			{Label: localizedLabel(locale, "关于我们", "關於我們", "About"), Href: "/about"},
		},
	}}
}

func collectCatalogOverviewSections(ctx context.Context, c *container.Container, locale string, catLimit, prodLimit, blogLimit int) []SemanticSection {
	var sections []SemanticSection
	if c.CategoryService != nil && catLimit > 0 {
		if categories, err := c.CategoryService.ListActive(); err == nil {
			links := make([]SemanticLink, 0, len(categories))
			for _, cat := range categories {
				name := pickLocalizedMapText(cat.NameJSON, locale)
				if name == "" {
					name = cat.Slug
				}
				links = append(links, SemanticLink{
					Label: name,
					Href:  "/categories/" + url.PathEscape(cat.Slug),
				})
				if len(links) >= catLimit {
					break
				}
			}
			if len(links) > 0 {
				sections = append(sections, SemanticSection{
					Heading: localizedLabel(locale, "商品分类", "商品分類", "Categories"),
					Links:   links,
				})
			}
		}
	}
	if c.ProductReadService != nil && prodLimit > 0 {
		if products, _, err := c.ProductReadService.ListPublic("", "", 1, prodLimit); err == nil {
			links := make([]SemanticLink, 0, len(products))
			for _, p := range products {
				name := pickLocalizedMapText(p.TitleJSON, locale)
				if name == "" {
					name = p.Slug
				}
				links = append(links, SemanticLink{
					Label: name + " (" + p.PriceAmount.String() + ")",
					Href:  "/products/" + url.PathEscape(p.Slug),
				})
			}
			if len(links) > 0 {
				sections = append(sections, SemanticSection{
					Heading: localizedLabel(locale, "热门商品", "熱門商品", "Featured Products"),
					Links:   links,
				})
			}
		}
	}
	if c.ContentPostService != nil && blogLimit > 0 {
		if posts, _, err := c.ContentPostService.ListPublic(ctx, contentapp.PublicPostQuery{
			Type:     constants.PostTypeBlog,
			Page:     1,
			PageSize: blogLimit,
		}); err == nil {
			links := make([]SemanticLink, 0, len(posts))
			for _, post := range posts {
				name := pickLocalizedMapText(post.TitleJSON, locale)
				if name == "" {
					name = post.Slug
				}
				links = append(links, SemanticLink{
					Label: name,
					Href:  "/blog/" + url.PathEscape(post.Slug),
				})
			}
			if len(links) > 0 {
				sections = append(sections, SemanticSection{
					Heading: localizedLabel(locale, "使用教程", "使用教學", "Tutorials"),
					Links:   links,
				})
			}
		}
	}
	return sections
}

func collectCategoryProductSections(c *container.Container, locale string, catID uint, catName string) []SemanticSection {
	var sections []SemanticSection
	if c.ProductReadService != nil {
		if products, _, err := c.ProductReadService.ListPublic(strconv.FormatUint(uint64(catID), 10), "", 1, 30); err == nil {
			links := make([]SemanticLink, 0, len(products))
			for _, p := range products {
				name := pickLocalizedMapText(p.TitleJSON, locale)
				if name == "" {
					name = p.Slug
				}
				links = append(links, SemanticLink{
					Label: name + " (" + p.PriceAmount.String() + ")",
					Href:  "/products/" + url.PathEscape(p.Slug),
				})
			}
			if len(links) > 0 {
				sections = append(sections, SemanticSection{
					Heading: catName,
					Links:   links,
				})
			}
		}
	}
	sections = append(sections, collectOverviewNavSection(locale)...)
	return sections
}

func collectBlogListSections(ctx context.Context, c *container.Container, locale string) []SemanticSection {
	var sections []SemanticSection
	if c.ContentPostService != nil {
		if posts, _, err := c.ContentPostService.ListPublic(ctx, contentapp.PublicPostQuery{
			Type:     constants.PostTypeBlog,
			Page:     1,
			PageSize: 30,
		}); err == nil {
			links := make([]SemanticLink, 0, len(posts))
			for _, post := range posts {
				name := pickLocalizedMapText(post.TitleJSON, locale)
				if name == "" {
					name = post.Slug
				}
				links = append(links, SemanticLink{
					Label: name,
					Href:  "/blog/" + url.PathEscape(post.Slug),
				})
			}
			if len(links) > 0 {
				sections = append(sections, SemanticSection{
					Heading: localizedLabel(locale, "全部教程", "全部教學", "All Guides"),
					Links:   links,
				})
			}
		}
	}
	sections = append(sections, collectOverviewNavSection(locale)...)
	return sections
}

func collectProductRelatedSections(ctx context.Context, c *container.Container, locale string, product *productdomain.Product) []SemanticSection {
	var sections []SemanticSection
	if product != nil && c.ContentPostService != nil {
		if posts, err := c.ContentPostService.ListPostsForProduct(ctx, product.ID, 6); err == nil && len(posts) > 0 {
			links := make([]SemanticLink, 0, len(posts))
			for _, post := range posts {
				name := pickLocalizedMapText(post.Title, locale)
				if name == "" {
					name = post.Slug
				}
				links = append(links, SemanticLink{
					Label: name,
					Href:  "/blog/" + url.PathEscape(post.Slug),
				})
			}
			sections = append(sections, SemanticSection{
				Heading: localizedLabel(locale, "相关使用教程", "相關使用教學", "Related Guides"),
				Links:   links,
			})
		}
	}
	sections = append(sections, collectOverviewNavSection(locale)...)
	return sections
}

func collectPostRelatedSections(ctx context.Context, c *container.Container, locale string, postID uint) []SemanticSection {
	var sections []SemanticSection
	if c.ContentPostService != nil {
		if products, err := c.ContentPostService.ListRelatedProducts(ctx, postID); err == nil && len(products) > 0 {
			links := make([]SemanticLink, 0, len(products))
			for _, p := range products {
				name := pickLocalizedMapText(p.Title, locale)
				if name == "" {
					name = p.Slug
				}
				links = append(links, SemanticLink{
					Label: name + " (" + p.PriceAmount.String() + ")",
					Href:  "/products/" + url.PathEscape(p.Slug),
				})
			}
			sections = append(sections, SemanticSection{
				Heading: localizedLabel(locale, "教程相关商品推荐", "教學相關商品推薦", "Related Products"),
				Links:   links,
			})
		}
	}
	sections = append(sections, collectOverviewNavSection(locale)...)
	return sections
}

func buildHomeJSONLD(baseURL, brandName, homeTitle, siteDesc, siteLogo string) []map[string]interface{} {
	if baseURL == "" {
		return nil
	}
	website := map[string]interface{}{
		"@context": "https://schema.org",
		"@type":    "WebSite",
		"name":     homeTitle,
		"url":      baseURL + "/",
		"potentialAction": map[string]interface{}{
			"@type":       "SearchAction",
			"target":      baseURL + "/products?search={search_term_string}",
			"query-input": "required name=search_term_string",
		},
	}
	if siteDesc != "" {
		website["description"] = siteDesc
	}
	org := map[string]interface{}{
		"@context": "https://schema.org",
		"@type":    "Organization",
		"name":     brandName,
		"url":      baseURL + "/",
	}
	if siteLogo != "" {
		org["logo"] = resolveAbsoluteAssetURL(baseURL, siteLogo)
	}
	return []map[string]interface{}{website, org}
}

func buildCollectionPageJSONLD(title, description, canonical string) map[string]interface{} {
	ld := map[string]interface{}{
		"@context": "https://schema.org",
		"@type":    "CollectionPage",
		"name":     title,
		"url":      canonical,
	}
	if description != "" {
		ld["description"] = description
	}
	return ld
}

func buildBreadcrumbJSONLD(baseURL string, items []SemanticLink) map[string]interface{} {
	list := make([]map[string]interface{}, 0, len(items))
	for i, item := range items {
		entry := map[string]interface{}{
			"@type":    "ListItem",
			"position": i + 1,
			"name":     item.Label,
		}
		if item.Href != "" {
			if baseURL != "" {
				entry["item"] = joinCanonicalURL(baseURL, item.Href)
			} else {
				entry["item"] = item.Href
			}
		}
		list = append(list, entry)
	}
	return map[string]interface{}{
		"@context":        "https://schema.org",
		"@type":           "BreadcrumbList",
		"itemListElement": list,
	}
}

func buildCategoryDescription(locale, brandName, catName string) string {
	switch locale {
	case "zh-TW":
		return brandName + " " + catName + " 專區，精選優質 " + catName + " 商品與帳號服務，支援 24 小時自動發貨與售後保障。"
	case "en-US":
		return brandName + " " + catName + " catalog with instant automated delivery, transparent pricing and verified support."
	default:
		return brandName + " " + catName + " 专区，提供精选 " + catName + " 商品与服务，支持 24 小时自动发货与售后保障。"
	}
}

func resolveProductAvailabilitySchema(product *productdomain.Product) string {
	if product == nil {
		return "https://schema.org/OutOfStock"
	}
	if strings.EqualFold(product.FulfillmentType, constants.FulfillmentTypeManual) {
		if len(product.SKUs) > 0 {
			for _, sku := range product.SKUs {
				if sku.IsActive && sku.ManualStockTotal != 0 {
					return "https://schema.org/InStock"
				}
			}
			return "https://schema.org/OutOfStock"
		}
		if product.ManualStockTotal == 0 {
			return "https://schema.org/OutOfStock"
		}
	}
	return "https://schema.org/InStock"
}

func resolveSEOBaseURL(ctx *gin.Context, c *container.Container) string {
	if c.SettingService != nil {
		if brand, err := c.SettingService.GetSiteBrand(); err == nil {
			if raw := strings.TrimRight(strings.TrimSpace(brand.SiteURL), "/"); raw != "" {
				return raw
			}
		}
	}
	scheme := "https"
	if proto := strings.TrimSpace(ctx.GetHeader("X-Forwarded-Proto")); proto != "" {
		scheme = strings.Split(proto, ",")[0]
	} else if ctx.Request.TLS == nil {
		scheme = "http"
	}
	host := strings.TrimSpace(ctx.Request.Host)
	if host == "" {
		return ""
	}
	return scheme + "://" + host
}

func readSiteSEOInfo(c *container.Container, locale string) (brandName, homeSEOTitle, siteDesc, siteKeywords, siteCurrency, siteLogo string) {
	siteCurrency = constants.SiteCurrencyDefault
	if c.SettingService == nil {
		return
	}
	cfg, err := c.SettingService.GetConfig(nil)
	if err != nil || cfg == nil {
		return
	}
	if brand, ok := cfg["brand"].(map[string]interface{}); ok {
		brandName = strings.TrimSpace(asString(brand["site_name"]))
		siteLogo = strings.TrimSpace(asString(brand["site_logo"]))
		if siteLogo == "" {
			siteLogo = strings.TrimSpace(asString(brand["site_icon"]))
		}
	}
	if seoMap, ok := cfg["seo"].(map[string]interface{}); ok {
		homeSEOTitle = pickLocalizedMapText(extractNestedMap(seoMap, "title"), locale)
		siteDesc = pickLocalizedMapText(extractNestedMap(seoMap, "description"), locale)
		siteKeywords = pickLocalizedMapText(extractNestedMap(seoMap, "keywords"), locale)
	}
	if homeSEOTitle == "" {
		homeSEOTitle = brandName
	}
	if cur := strings.TrimSpace(asString(cfg[constants.SettingFieldSiteCurrency])); cur != "" {
		siteCurrency = strings.ToUpper(cur)
	}
	return
}

func detectPreferredLocale(ctx *gin.Context) string {
	acceptLang := strings.TrimSpace(ctx.GetHeader("Accept-Language"))
	if acceptLang == "" {
		return "zh-CN"
	}
	for _, part := range strings.Split(acceptLang, ",") {
		lang := strings.ToLower(strings.TrimSpace(strings.Split(part, ";")[0]))
		if lang == "" {
			continue
		}
		if strings.Contains(lang, "zh-tw") || strings.Contains(lang, "zh-hk") || strings.Contains(lang, "zh-hant") {
			return "zh-TW"
		}
		if strings.HasPrefix(lang, "zh") {
			return "zh-CN"
		}
		if strings.HasPrefix(lang, "en") {
			return "en-US"
		}
		return "zh-CN"
	}
	return "zh-CN"
}

func pickLocalizedMapText(m map[string]interface{}, locale string) string {
	if len(m) == 0 {
		return ""
	}
	for _, key := range []string{locale, "zh-CN", "en-US", "zh-TW"} {
		if v := strings.TrimSpace(asString(m[key])); v != "" {
			return v
		}
	}
	for _, raw := range m {
		if v := strings.TrimSpace(asString(raw)); v != "" {
			return v
		}
	}
	return ""
}

func extractNestedMap(m map[string]interface{}, key string) map[string]interface{} {
	if len(m) == 0 {
		return nil
	}
	if nested, ok := m[key].(map[string]interface{}); ok {
		return nested
	}
	if str, ok := m[key].(string); ok && strings.TrimSpace(str) != "" {
		return map[string]interface{}{"zh-CN": str}
	}
	return nil
}

func truncatePlainText(raw string, maxRunes int) string {
	cleaned := htmlTagPattern.ReplaceAllString(raw, " ")
	cleaned = strings.NewReplacer("#", " ", "*", " ", "`", " ", ">", " ").Replace(cleaned)
	cleaned = whitespacePattern.ReplaceAllString(strings.TrimSpace(cleaned), " ")
	runes := []rune(cleaned)
	if len(runes) <= maxRunes {
		return cleaned
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "..."
}

func joinSEOTitle(pageTitle, siteName string) string {
	pageTitle = strings.TrimSpace(pageTitle)
	siteName = strings.TrimSpace(siteName)
	if pageTitle == "" {
		return siteName
	}
	if siteName == "" || strings.EqualFold(pageTitle, siteName) {
		return pageTitle
	}
	return pageTitle + " - " + siteName
}

func joinCanonicalURL(baseURL, reqPath string) string {
	if baseURL == "" {
		return ""
	}
	if reqPath == "" || reqPath == "/" {
		return baseURL + "/"
	}
	return baseURL + "/" + strings.TrimLeft(reqPath, "/")
}

func resolveAbsoluteAssetURL(baseURL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if baseURL == "" {
		return raw
	}
	if u, err := url.Parse(baseURL); err == nil {
		return u.Scheme + "://" + u.Host + "/" + strings.TrimLeft(raw, "/")
	}
	return raw
}

func localizedLabel(locale, zhCN, zhTW, enUS string) string {
	switch locale {
	case "zh-TW":
		return zhTW
	case "en-US":
		return enUS
	default:
		return zhCN
	}
}

func asString(v interface{}) string {
	s, _ := v.(string)
	return s
}
