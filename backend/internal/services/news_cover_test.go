package services

import (
	"errors"
	"testing"

	"showtime-backend/internal/dto"
)

// Every article needs a cover, a photo or a video, so no news card or page can
// show an empty image box. validateFeaturedMedia is where the News form, the Team
// of the Week story and the Fantasy quick add all pass through.
func TestValidateFeaturedMedia_RequiresACover(t *testing.T) {
	tests := []struct {
		name    string
		req     dto.CreateNewsRequest
		wantErr error
	}{
		{"photo", dto.CreateNewsRequest{FeaturedMediaType: "image", FeaturedImage: "https://cdn.example/a.webp"}, nil},
		{"photo when the type is left out", dto.CreateNewsRequest{FeaturedImage: "https://cdn.example/a.webp"}, nil},
		{"video", dto.CreateNewsRequest{FeaturedMediaType: "youtube", FeaturedYoutubeURL: "https://youtu.be/abc"}, nil},
		{"no cover at all", dto.CreateNewsRequest{}, ErrNewsCoverRequired},
		{"photo type with a blank image", dto.CreateNewsRequest{FeaturedMediaType: "image", FeaturedImage: "   "}, ErrNewsCoverRequired},
		{"a video link is not a photo", dto.CreateNewsRequest{FeaturedMediaType: "image", FeaturedYoutubeURL: "https://youtu.be/abc"}, ErrNewsCoverRequired},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := tc.req
			if err := validateFeaturedMedia(&req); !errors.Is(err, tc.wantErr) {
				t.Errorf("got %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestValidateFeaturedMedia_VideoNeedsALink(t *testing.T) {
	for _, link := range []string{"", "   "} {
		req := dto.CreateNewsRequest{FeaturedMediaType: "youtube", FeaturedYoutubeURL: link}
		if err := validateFeaturedMedia(&req); err == nil {
			t.Errorf("a video cover with link %q was accepted", link)
		}
	}
}
