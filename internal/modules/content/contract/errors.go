package contract

import "errors"

var (
	ErrNotFound                      = errors.New("not found")
	ErrSlugExists                    = errors.New("slug exists")
	ErrCategoryParentInvalid         = errors.New("category parent invalid")
	ErrCategoryInUse                 = errors.New("category in use")
	ErrInvalidPostType               = errors.New("invalid post type")
	ErrPostCategoryInvalid           = errors.New("post category invalid")
	ErrPostNoticeCategoryUnsupported = errors.New("post notice category unsupported")
	ErrInvalidBanner                 = errors.New("invalid banner")
	ErrMediaNotFound                 = errors.New("media not found")
	ErrMediaNameEmpty                = errors.New("media name empty")
	ErrFriendLinkInvalid             = errors.New("friend link invalid")
	ErrFriendLinkURLInvalid          = errors.New("friend link url invalid")
	ErrFriendLinkURLExists           = errors.New("friend link url exists")
	ErrFriendLinkStatusInvalid       = errors.New("friend link status invalid")
	ErrFriendLinkRateLimited         = errors.New("friend link rate limited")
	ErrFriendLinkApplyDisabled       = errors.New("friend link apply disabled")
)
