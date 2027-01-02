package network

import "strings"

// FileURL resolves a drive file to the URL that serves it: a storage URL
// when the server gave one (federated files carry their own), else the
// server's drive endpoint for the file's id.
func FileURL(server, id, storage string) string {
	if s := strings.TrimSpace(storage); s != "" {
		return s
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	return strings.TrimRight(server, "/") + "/drive/files/" + id
}

// AttachmentURL resolves an attachment to the URL that serves it.
func AttachmentURL(server string, a Attachment) string {
	return FileURL(server, a.ID, a.URL)
}

// PublisherAvatarURL resolves a publisher's avatar to the URL that serves it.
func PublisherAvatarURL(server string, p *Publisher) string {
	if p == nil || p.Picture == nil {
		return ""
	}
	return FileURL(server, p.Picture.ID, p.Picture.URL)
}

// PublisherAvatarBlurHash returns the BlurHash placeholder for a publisher's avatar.
func PublisherAvatarBlurHash(p *Publisher) string {
	if p == nil {
		return ""
	}
	return p.Picture.BlurHash()
}

// PostWebURL is a post's address on the web.
func PostWebURL(p Post) string {
	return "https://solian.app/posts/" + p.ID
}

// StickerLookupURL resolves a custom sticker symbol (pack+slug) to its image
// URL on the Solar Network server.
func StickerLookupURL(server, symbol string) string {
	symbol = strings.TrimSpace(symbol)
	if symbol == "" {
		return ""
	}
	return strings.TrimRight(server, "/") + "/sphere/stickers/lookup/" + symbol + "/open"
}

// AccountPictureURL resolves an account snapshot's profile picture to the URL
// that serves it.
func AccountPictureURL(server string, a *Account) string {
	if a == nil || a.Profile == nil || a.Profile.Picture == nil {
		return ""
	}
	return FileURL(server, a.Profile.Picture.ID, a.Profile.Picture.URL)
}

// AccountPictureBlurHash returns the BlurHash placeholder for an account's picture.
func AccountPictureBlurHash(a *Account) string {
	if a == nil || a.Profile == nil {
		return ""
	}
	return a.Profile.Picture.BlurHash()
}

// AccountBackgroundURL resolves an account snapshot's profile background.
func AccountBackgroundURL(server string, a *Account) string {
	if a == nil || a.Profile == nil || a.Profile.Background == nil {
		return ""
	}
	return FileURL(server, a.Profile.Background.ID, a.Profile.Background.URL)
}

// CurrentAccountPictureURL resolves the signed-in account's profile picture.
func CurrentAccountPictureURL(server string, a *CurrentAccount) string {
	if a == nil || a.Profile == nil || a.Profile.Picture == nil {
		return ""
	}
	return FileURL(server, a.Profile.Picture.ID, a.Profile.Picture.URL)
}

// CurrentAccountPictureBlurHash returns the BlurHash placeholder for the signed-in account's picture.
func CurrentAccountPictureBlurHash(a *CurrentAccount) string {
	if a == nil || a.Profile == nil {
		return ""
	}
	return a.Profile.Picture.BlurHash()
}

// CurrentAccountBackgroundURL resolves the signed-in account's profile background.
func CurrentAccountBackgroundURL(server string, a *CurrentAccount) string {
	if a == nil || a.Profile == nil || a.Profile.Background == nil {
		return ""
	}
	return FileURL(server, a.Profile.Background.ID, a.Profile.Background.URL)
}

// RealmPictureURL resolves a realm's picture to the URL that serves it.
func RealmPictureURL(server string, r *Realm) string {
	if r == nil || r.Picture == nil {
		return ""
	}
	return FileURL(server, r.Picture.ID, r.Picture.URL)
}

// RealmPictureBlurHash returns the BlurHash placeholder for a realm's picture.
func RealmPictureBlurHash(r *Realm) string {
	if r == nil {
		return ""
	}
	return r.Picture.BlurHash()
}

// RealmBackgroundURL resolves a realm's banner background to the URL that serves it.
func RealmBackgroundURL(server string, r *Realm) string {
	if r == nil || r.Background == nil {
		return ""
	}
	return FileURL(server, r.Background.ID, r.Background.URL)
}

// RealmWebURL is a realm's address on the web.
func RealmWebURL(r Realm) string {
	return "https://solian.app/realms/" + r.Slug
}

// AccountWebURL is an account's profile address on the web.
func AccountWebURL(name string) string {
	return "https://solian.app/accounts/" + strings.TrimPrefix(strings.TrimSpace(name), "@")
}

// ImageRatio is the shape a card gives a single image: the picture's own
// aspect ratio, bounded so a panorama does not become a strip and a tall
// screenshot does not take the whole feed.
func ImageRatio(a Attachment) float32 {
	ratio := float32(16.0 / 9.0)
	if a.Width > 0 && a.Height > 0 {
		ratio = float32(a.Width / a.Height)
	}
	if ratio < 0.66 {
		return 0.66
	}
	if ratio > 1.91 {
		return 1.91
	}
	return ratio
}
