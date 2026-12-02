package catalog

import (
	"context"
	"fmt"

	"lunyu/internal/domain/catalog"
)

// ListSages 读取上架智者目录，优先走缓存。
type ListSages struct {
	repository SageRepository
	cache      DirectoryCache
}

// NewListSages 装配取目录用例。
func NewListSages(repository SageRepository, cache DirectoryCache) *ListSages {
	return &ListSages{repository: repository, cache: cache}
}

// Execute 返回当前上架的智者目录。
func (l *ListSages) Execute(ctx context.Context) (Directory, error) {
	if cached, ok := l.cache.Load(ctx); ok {
		return cached, nil
	}
	sages, err := l.repository.ListOnline(ctx)
	if err != nil {
		return Directory{}, fmt.Errorf("list online sages: %w", ErrUnavailable)
	}
	directory := Directory{Items: sages}
	if directory.Items == nil {
		directory.Items = []catalog.Sage{}
	}
	l.cache.Store(ctx, directory)
	return directory, nil
}
