// ================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// You can delete these comments if you wish manually maintain this interface file.
// ================================================================================

package service

import (
	"context"

	v1 "hinay.cn/admin/api/cms/v1"
)

type (
	ICmsArticle interface {
		// List 文章分页列表 (不含正文; 置顶优先, 再按发布时间/ID 倒序)。
		List(ctx context.Context, in *v1.CmsArticleListReq) (res *v1.CmsArticleListRes, err error)
		// Detail 文章详情 (含正文): 图片引用出站重写 (s3:// → 预签名), 封面同。
		Detail(ctx context.Context, in *v1.CmsArticleDetailReq) (res *v1.CmsArticleDetailRes, err error)
		// Create 新增文章 (正文 XSS 白名单过滤 + 图片引用归一后入库; status=1 时直接发布)。
		Create(ctx context.Context, in *v1.CmsArticleCreateReq) (res *v1.CmsArticleCreateRes, err error)
		// Update 修改文章 (正文 XSS 白名单过滤 + 图片引用归一后入库; 状态由发布/下架动作管理)。
		Update(ctx context.Context, in *v1.CmsArticleUpdateReq) (res *v1.CmsArticleUpdateRes, err error)
		// Delete 删除文章 (软删)。
		Delete(ctx context.Context, in *v1.CmsArticleDeleteReq) (res *v1.CmsArticleDeleteRes, err error)
		// Publish 发布文章: 草稿/已下架 → 已发布; 已发布幂等成功 (编辑页「保存并发布」
		// 对已发布文章重入不再报错), 首次发布写 publish_at (重发保留原时间)。
		Publish(ctx context.Context, in *v1.CmsArticlePublishReq) (res *v1.CmsArticlePublishRes, err error)
		// Offline 下架文章: 已发布 → 已下架 (内容保留, 可再发布)。
		Offline(ctx context.Context, in *v1.CmsArticleOfflineReq) (res *v1.CmsArticleOfflineRes, err error)
	}
	ICmsCategory interface {
		// List 栏目分页列表。
		List(ctx context.Context, in *v1.CmsCategoryListReq) (res *v1.CmsCategoryListRes, err error)
		// All 启用栏目全量 (文章表单下拉)。
		// 收窄到数据租户: 平台超管未切换时取平台租户栏目, 同 posts/all。
		All(ctx context.Context, in *v1.CmsCategoryAllReq) (res *v1.CmsCategoryAllRes, err error)
		// Create 新增栏目 (code 租户内唯一 —— uk 唯一键兜底, 预检给友好报错)。
		Create(ctx context.Context, in *v1.CmsCategoryCreateReq) (res *v1.CmsCategoryCreateRes, err error)
		// Update 修改栏目 (code 不可改: 唯一键即语义)。
		Update(ctx context.Context, in *v1.CmsCategoryUpdateReq) (res *v1.CmsCategoryUpdateRes, err error)
		// Delete 删除栏目: 栏目下还有未删文章时拒绝 (强制运营先移走文章, 避免文章悬空)。
		Delete(ctx context.Context, in *v1.CmsCategoryDeleteReq) (res *v1.CmsCategoryDeleteRes, err error)
	}
)

var (
	localCmsArticle  ICmsArticle
	localCmsCategory ICmsCategory
)

func CmsArticle() ICmsArticle {
	if localCmsArticle == nil {
		panic("implement not found for interface ICmsArticle, forgot register?")
	}
	return localCmsArticle
}

func RegisterCmsArticle(i ICmsArticle) {
	localCmsArticle = i
}

func CmsCategory() ICmsCategory {
	if localCmsCategory == nil {
		panic("implement not found for interface ICmsCategory, forgot register?")
	}
	return localCmsCategory
}

func RegisterCmsCategory(i ICmsCategory) {
	localCmsCategory = i
}
