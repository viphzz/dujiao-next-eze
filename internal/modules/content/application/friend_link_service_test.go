package application

import (
	"context"
	"errors"
	"testing"

	"github.com/dujiao-next/internal/modules/content/contract"
	"github.com/dujiao-next/internal/modules/content/domain"
)

type friendLinkStoreStub struct {
	nextID uint
	items  []domain.FriendLink
}

type friendLinkConfigStub struct {
	enabled bool
}

func (c *friendLinkConfigStub) IsApplyEnabled(_ context.Context) (bool, error) {
	return c.enabled, nil
}

func (c *friendLinkConfigStub) SetApplyEnabled(_ context.Context, enabled bool) error {
	c.enabled = enabled
	return nil
}

func (s *friendLinkStoreStub) List(_ context.Context, query contract.FriendLinkQuery) ([]domain.FriendLink, int64, error) {
	var out []domain.FriendLink
	for _, item := range s.items {
		if item.DeletedAt != nil {
			continue
		}
		if query.Status != "" && item.Status != query.Status {
			continue
		}
		out = append(out, item)
	}
	return out, int64(len(out)), nil
}

func (s *friendLinkStoreStub) ListApproved(_ context.Context) ([]domain.FriendLink, error) {
	var out []domain.FriendLink
	for _, item := range s.items {
		if item.DeletedAt == nil && item.Status == domain.FriendLinkStatusApproved {
			out = append(out, item)
		}
	}
	return out, nil
}

func (s *friendLinkStoreStub) GetByID(_ context.Context, id uint) (*domain.FriendLink, error) {
	for i := range s.items {
		if s.items[i].DeletedAt == nil && s.items[i].ID == id {
			cp := s.items[i]
			return &cp, nil
		}
	}
	return nil, nil
}

func (s *friendLinkStoreStub) Create(_ context.Context, link *domain.FriendLink) error {
	s.nextID++
	link.ID = s.nextID
	s.items = append(s.items, *link)
	return nil
}

func (s *friendLinkStoreStub) Update(_ context.Context, link *domain.FriendLink) error {
	for i := range s.items {
		if s.items[i].ID == link.ID && s.items[i].DeletedAt == nil {
			s.items[i] = *link
			return nil
		}
	}
	return nil
}

func (s *friendLinkStoreStub) UpdateStatus(_ context.Context, id uint, status, reviewNote string) error {
	for i := range s.items {
		if s.items[i].ID == id && s.items[i].DeletedAt == nil {
			s.items[i].Status = status
			s.items[i].ReviewNote = reviewNote
		}
	}
	return nil
}

func (s *friendLinkStoreStub) Delete(_ context.Context, id uint) error {
	var kept []domain.FriendLink
	for _, item := range s.items {
		if item.ID != id {
			kept = append(kept, item)
		}
	}
	s.items = kept
	return nil
}

func (s *friendLinkStoreStub) CountByNormalizedURL(_ context.Context, normalizedURL string, statuses []string, excludeID *uint) (int64, error) {
	var count int64
	statusSet := make(map[string]struct{}, len(statuses))
	for _, st := range statuses {
		statusSet[st] = struct{}{}
	}
	for _, item := range s.items {
		if item.DeletedAt != nil {
			continue
		}
		if excludeID != nil && item.ID == *excludeID {
			continue
		}
		if item.NormalizedURL != normalizedURL {
			continue
		}
		if len(statusSet) > 0 {
			if _, ok := statusSet[item.Status]; !ok {
				continue
			}
		}
		count++
	}
	return count, nil
}

func (s *friendLinkStoreStub) CountByStatus(_ context.Context, status string) (int64, error) {
	var count int64
	for _, item := range s.items {
		if item.DeletedAt == nil && item.Status == status {
			count++
		}
	}
	return count, nil
}

func (s *friendLinkStoreStub) CountPendingByIP(_ context.Context, ip string) (int64, error) {
	var count int64
	for _, item := range s.items {
		if item.DeletedAt == nil && item.Status == domain.FriendLinkStatusPending && item.ApplicantIP == ip {
			count++
		}
	}
	return count, nil
}

func TestFriendLinkServiceApplySecurityAndFlow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := &friendLinkStoreStub{}
	cfg := &friendLinkConfigStub{enabled: true}
	svc := NewFriendLinkService(store).WithConfigStore(cfg)

	// Honeypot triggers rejection
	if _, err := svc.Apply(ctx, ApplyFriendLinkInput{
		Name:      "Bot Site",
		URL:       "https://bot.example.com",
		WebsiteHP: "spam",
	}); !errors.Is(err, contract.ErrFriendLinkInvalid) {
		t.Fatalf("expected ErrFriendLinkInvalid for honeypot, got %v", err)
	}

	// Reject javascript:, localhost, bare public/private IPs, non-standard ports, malformed host
	for _, badURL := range []string{
		"javascript:alert(1)",
		"http://localhost:8080/test",
		"http://127.0.0.1/admin",
		"https://192.168.1.1/",
		"http://1.2.3.4/",
		"https://example.com:8080/",
		"https://user:pass@example.com/",
		"not-a-url",
	} {
		if _, err := svc.Apply(ctx, ApplyFriendLinkInput{Name: "Bad", URL: badURL}); !errors.Is(err, contract.ErrFriendLinkURLInvalid) {
			t.Fatalf("expected ErrFriendLinkURLInvalid for %q, got %v", badURL, err)
		}
	}

	// Valid apply goes into pending and does NOT appear in ListPublic; Logo stays empty
	created, err := svc.Apply(ctx, ApplyFriendLinkInput{
		Name:        "Example Blog",
		URL:         "https://WWW.EXAMPLE.COM/",
		Description: "Tech notes",
		Contact:     "@example",
		ApplicantIP: "203.0.113.10",
	})
	if err != nil {
		t.Fatalf("unexpected Apply error: %v", err)
	}
	if created.Status != domain.FriendLinkStatusPending || created.Source != domain.FriendLinkSourceApply || created.Logo != "" {
		t.Fatalf("unexpected status/source/logo: %+v", created)
	}

	publicList, err := svc.ListPublic(ctx)
	if err != nil {
		t.Fatalf("ListPublic error: %v", err)
	}
	if len(publicList) != 0 {
		t.Fatalf("pending link must not appear in ListPublic, got %d", len(publicList))
	}

	// Query-string / scheme / www variants for the same canonical domain must be rejected
	for _, dupURL := range []string{
		"https://example.com",
		"http://example.com/?a=1",
		"https://www.example.com/blog?ref=spam",
	} {
		if _, err := svc.Apply(ctx, ApplyFriendLinkInput{
			Name:        "Dup",
			URL:         dupURL,
			ApplicantIP: "203.0.113.99",
		}); !errors.Is(err, contract.ErrFriendLinkURLExists) {
			t.Fatalf("expected ErrFriendLinkURLExists for %q, got %v", dupURL, err)
		}
	}

	// Approve then verify public list
	if err := svc.UpdateStatus(ctx, created.ID, domain.FriendLinkStatusApproved, "ok"); err != nil {
		t.Fatalf("UpdateStatus error: %v", err)
	}
	publicList, err = svc.ListPublic(ctx)
	if err != nil || len(publicList) != 1 || publicList[0].ID != created.ID {
		t.Fatalf("expected approved link in public list, got %+v err=%v", publicList, err)
	}

	// Closing applications rejects new Apply calls immediately
	if err := svc.SetApplyEnabled(ctx, false); err != nil {
		t.Fatalf("SetApplyEnabled error: %v", err)
	}
	if _, err := svc.Apply(ctx, ApplyFriendLinkInput{
		Name: "Closed Site",
		URL:  "https://another.example.org",
	}); !errors.Is(err, contract.ErrFriendLinkApplyDisabled) {
		t.Fatalf("expected ErrFriendLinkApplyDisabled when closed, got %v", err)
	}
}

func TestFriendLinkServiceIPPendingCapAndAdminCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := &friendLinkStoreStub{}
	svc := NewFriendLinkService(store)

	for i := 0; i < maxFriendLinkPendingPerIP; i++ {
		_, err := svc.Apply(ctx, ApplyFriendLinkInput{
			Name:        "Site",
			URL:         "https://site" + string(rune('a'+i)) + ".example.com",
			ApplicantIP: "198.51.100.7",
		})
		if err != nil {
			t.Fatalf("apply %d failed: %v", i, err)
		}
	}
	if _, err := svc.Apply(ctx, ApplyFriendLinkInput{
		Name:        "Site Over Cap",
		URL:         "https://overcap.example.com",
		ApplicantIP: "198.51.100.7",
	}); !errors.Is(err, contract.ErrFriendLinkRateLimited) {
		t.Fatalf("expected ErrFriendLinkRateLimited, got %v", err)
	}

	adminCreated, err := svc.CreateAdmin(ctx, AdminFriendLinkInput{
		Name:        "Partner",
		URL:         "https://partner.example.org",
		Description: "Official partner",
		SortOrder:   10,
	})
	if err != nil {
		t.Fatalf("CreateAdmin failed: %v", err)
	}
	if adminCreated.Status != domain.FriendLinkStatusApproved || adminCreated.Source != domain.FriendLinkSourceAdmin {
		t.Fatalf("expected approved/admin, got %+v", adminCreated)
	}

	items, total, pendingCount, err := svc.ListAdmin(ctx, contract.FriendLinkQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("ListAdmin failed: %v", err)
	}
	if len(items) != maxFriendLinkPendingPerIP+1 || total != int64(maxFriendLinkPendingPerIP+1) || pendingCount != int64(maxFriendLinkPendingPerIP) {
		t.Fatalf("unexpected ListAdmin result: len=%d total=%d pending=%d", len(items), total, pendingCount)
	}

	if err := svc.DeleteAdmin(ctx, adminCreated.ID); err != nil {
		t.Fatalf("DeleteAdmin failed: %v", err)
	}
	if err := svc.DeleteAdmin(ctx, adminCreated.ID); !errors.Is(err, contract.ErrNotFound) {
		t.Fatalf("expected ErrNotFound on second delete, got %v", err)
	}
}
