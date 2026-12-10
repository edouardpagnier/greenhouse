package desktop

import (
	"context"

	"github.com/edouardpagnier/greenhouse/internal/review"
)

// ReviewService gives the review of the day to the frontend.
type ReviewService struct {
	review *review.Service
}

// Items returns the topics worth a decision, most pressing first.
func (s *ReviewService) Items(ctx context.Context) ([]review.Item, error) {
	return s.review.Items(ctx)
}

// Due reports whether to show the review by itself, once a day.
func (s *ReviewService) Due(ctx context.Context) (bool, error) { return s.review.Due(ctx) }

// Seen records that it was shown.
func (s *ReviewService) Seen(ctx context.Context) error { return s.review.Seen(ctx) }
