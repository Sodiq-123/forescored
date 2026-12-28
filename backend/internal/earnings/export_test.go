package earnings

import "context"

// SetGet replaces the Nasdaq client. (The tests live outside the package
// because the store they need imports it.)
func (s *Service) SetGet(f func(ctx context.Context, url string) ([]byte, error)) {
	s.http = getFunc(f)
}

type getFunc func(ctx context.Context, url string) ([]byte, error)

func (f getFunc) Get(ctx context.Context, url string, _ map[string]string) ([]byte, error) {
	return f(ctx, url)
}
