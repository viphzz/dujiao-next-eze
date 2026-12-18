package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/sitemap/contract"
)

type catalogStub struct {
	calls      int
	categories []contract.Category
	products   []contract.Product
}

func (c *catalogStub) ListActiveCategories() ([]contract.Category, error) {
	c.calls++
	return c.categories, nil
}

func (c *catalogStub) ListActiveProducts(int) ([]contract.Product, error) {
	c.calls++
	return c.products, nil
}

type postStub struct {
	calls int
	posts []contract.PublishedPost
}

func (p *postStub) ListPublishedPosts(context.Context, int) ([]contract.PublishedPost, error) {
	p.calls++
	return p.posts, nil
}

type cacheStub struct {
	value    string
	setKey   string
	setValue string
	setTTL   time.Duration
}

func (c *cacheStub) GetString(context.Context, string) (string, error) {
	return c.value, nil
}

func (c *cacheStub) SetString(_ context.Context, key, value string, ttl time.Duration) error {
	c.setKey = key
	c.setValue = value
	c.setTTL = ttl
	return nil
}

func TestGenerateReturnsCachedDocumentWithoutReadingSources(t *testing.T) {
	catalog := &catalogStub{}
	posts := &postStub{}
	cache := &cacheStub{value: "<cached/>"}
	service, err := NewService(catalog, posts, cache)
	if err != nil {
		t.Fatalf("new service failed: %v", err)
	}

	got, err := service.Generate(context.Background(), "https://example.com/")
	if err != nil {
		t.Fatalf("generate failed: %v", err)
	}
	if got != "<cached/>" {
		t.Fatalf("cached document got %q", got)
	}
	if catalog.calls != 0 || posts.calls != 0 {
		t.Fatalf("cache hit must skip sources: catalog=%d posts=%d", catalog.calls, posts.calls)
	}
}

func TestGenerateCachesRenderedDocument(t *testing.T) {
	catalog := &catalogStub{}
	posts := &postStub{}
	cache := &cacheStub{}
	service, err := NewService(catalog, posts, cache)
	if err != nil {
		t.Fatalf("new service failed: %v", err)
	}

	document, err := service.Generate(context.Background(), "https://example.com/")
	if err != nil {
		t.Fatalf("generate failed: %v", err)
	}
	if cache.setKey != "sitemap:xml:https://example.com" {
		t.Fatalf("cache key got %q", cache.setKey)
	}
	if cache.setValue != document || cache.setValue == "" {
		t.Fatal("rendered document was not written to cache")
	}
	if cache.setTTL != 5*time.Minute {
		t.Fatalf("cache ttl got %s", cache.setTTL)
	}
	if catalog.calls != 2 || posts.calls != 1 {
		t.Fatalf("cache miss source calls: catalog=%d posts=%d", catalog.calls, posts.calls)
	}
}

func TestGenerateFiltersNoticePostsAndEmptyCategories(t *testing.T) {
	now := time.Now().UTC()
	catalog := &catalogStub{
		categories: []contract.Category{
			{ID: 1, ParentID: 0, Slug: "ai", CreatedAt: now},
			{ID: 2, ParentID: 1, Slug: "chatgpt", CreatedAt: now},
			{ID: 3, ParentID: 0, Slug: "twitter", CreatedAt: now},
		},
		products: []contract.Product{
			{CategoryID: 2, Slug: "chatgpt-plus", UpdatedAt: now},
		},
	}
	posts := &postStub{
		posts: []contract.PublishedPost{
			{Slug: "tg-complete-guide", Type: "blog", CreatedAt: now},
			{Slug: "123", Type: "notice", CreatedAt: now},
		},
	}
	service, err := NewService(catalog, posts, &cacheStub{})
	if err != nil {
		t.Fatalf("new service failed: %v", err)
	}

	doc, err := service.Generate(context.Background(), "https://eze.ee")
	if err != nil {
		t.Fatalf("generate failed: %v", err)
	}
	for _, want := range []string{
		"https://eze.ee/categories/ai",
		"https://eze.ee/categories/chatgpt",
		"https://eze.ee/products/chatgpt-plus",
		"https://eze.ee/blog/tg-complete-guide",
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("expected sitemap to contain %q\n%s", want, doc)
		}
	}
	for _, unwanted := range []string{
		"https://eze.ee/categories/twitter",
		"https://eze.ee/blog/123",
	} {
		if strings.Contains(doc, unwanted) {
			t.Fatalf("expected sitemap not to contain %q\n%s", unwanted, doc)
		}
	}

	urls, err := service.CollectURLs(context.Background(), "https://eze.ee/")
	if err != nil {
		t.Fatalf("CollectURLs failed: %v", err)
	}
	if len(urls) == 0 {
		t.Fatal("expected non-empty URLs")
	}
}
