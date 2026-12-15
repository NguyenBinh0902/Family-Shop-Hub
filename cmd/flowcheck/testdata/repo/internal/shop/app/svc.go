package app

import "context"

// Service runs the use cases.
type Service struct{}

// CreateItem creates an item.
func (s *Service) CreateItem(
	ctx context.Context,
	name string,
) (string, error) {
	return name, nil
}
