// Package catalog 定义智者目录的用例与端口。
package catalog

import (
	"context"
	"errors"

	"lunyu/internal/domain/catalog"
)

// ErrUnavailable 表示目录暂时取不到，HTTP 层映射为 503。
var ErrUnavailable = errors.New("sage directory unavailable")

// Directory 是目录接口的完整结果。
type Directory struct {
	Items []catalog.Sage
}

// Total 返回本次下发的智者条数。
func (d Directory) Total() int { return len(d.Items) }

// SageRepository 读取已上架的智者档案。
type SageRepository interface {
	ListOnline(ctx context.Context) ([]catalog.Sage, error)
}

// DirectoryCache 保存上一次成功取得的目录，进程内实现即可满足首版。
type DirectoryCache interface {
	Load(ctx context.Context) (Directory, bool)
	Store(ctx context.Context, directory Directory)
}
