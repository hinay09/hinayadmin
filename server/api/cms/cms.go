// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package cms

import (
	"context"

	"hinay.cn/admin/api/cms/v1"
)

type ICmsV1 interface {
	CmsCategoryList(ctx context.Context, req *v1.CmsCategoryListReq) (res *v1.CmsCategoryListRes, err error)
	CmsCategoryAll(ctx context.Context, req *v1.CmsCategoryAllReq) (res *v1.CmsCategoryAllRes, err error)
	CmsCategoryCreate(ctx context.Context, req *v1.CmsCategoryCreateReq) (res *v1.CmsCategoryCreateRes, err error)
	CmsCategoryUpdate(ctx context.Context, req *v1.CmsCategoryUpdateReq) (res *v1.CmsCategoryUpdateRes, err error)
	CmsCategoryDelete(ctx context.Context, req *v1.CmsCategoryDeleteReq) (res *v1.CmsCategoryDeleteRes, err error)
	CmsArticleList(ctx context.Context, req *v1.CmsArticleListReq) (res *v1.CmsArticleListRes, err error)
	CmsArticleCreate(ctx context.Context, req *v1.CmsArticleCreateReq) (res *v1.CmsArticleCreateRes, err error)
	CmsArticleUpdate(ctx context.Context, req *v1.CmsArticleUpdateReq) (res *v1.CmsArticleUpdateRes, err error)
	CmsArticleDetail(ctx context.Context, req *v1.CmsArticleDetailReq) (res *v1.CmsArticleDetailRes, err error)
	CmsArticleDelete(ctx context.Context, req *v1.CmsArticleDeleteReq) (res *v1.CmsArticleDeleteRes, err error)
	CmsArticlePublish(ctx context.Context, req *v1.CmsArticlePublishReq) (res *v1.CmsArticlePublishRes, err error)
	CmsArticleOffline(ctx context.Context, req *v1.CmsArticleOfflineReq) (res *v1.CmsArticleOfflineRes, err error)
}
