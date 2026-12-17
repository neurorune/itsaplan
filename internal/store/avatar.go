package store

import "strings"

// AvatarURL is the public path that serves a user's uploaded avatar.
func AvatarURL(userID string) string { return "/avatars/" + userID + "/raw" }

// AvatarImage normalizes a user's stored image for API responses. Uploaded
// avatars are kept as storage keys in the database (the raw route opens the
// key), while clients expect the relative serve URL. Absolute URLs, data URLs
// and values that are already a path are returned unchanged.
func AvatarImage(userID string, image *string) *string {
	if image == nil || *image == "" {
		return nil
	}
	v := *image
	if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") ||
		strings.HasPrefix(v, "data:") || strings.HasPrefix(v, "/") {
		return image
	}
	url := AvatarURL(userID)
	return &url
}

// IsOwnAvatarURL reports whether image is the serve URL of this user's avatar,
// optionally with a cache-busting query string.
func IsOwnAvatarURL(userID, image string) bool {
	return strings.HasPrefix(image, AvatarURL(userID)+"?") || image == AvatarURL(userID)
}
