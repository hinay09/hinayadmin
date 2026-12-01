// ================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// You can delete these comments if you wish manually maintain this interface file.
// ================================================================================

package service

import (
	"context"

	v1 "hinay.cn/admin/api/ai/v1"
)

type (
	IAi interface {
		// ChatStream AI 对话: 逐段回调增量内容与思考过程。
		// 前端仅上送本轮 message + sessionId, 历史由服务端会话记忆 (MySQL) 提供;
		// 思考来源: ① reasoning_content 独立字段 (DeepSeek-R1 等, eino 映射到 msg.ReasoningContent);
		//
		//	② content 内联 <think>...</think> 标签 (vLLM 自部署网关, thinkSplitter 拆分)。
		//
		// 工具循环由 react agent 驱动 (模型原生 function calling), 工具步骤事件由 stepTool 装饰器发出。
		ChatStream(ctx context.Context, in *v1.AiChatReq, emit *v1.AiStreamEmit) error
		// AiConfig 配置状态 (供前端提示)。
		AiConfig(ctx context.Context, in *v1.AiConfigReq) (res *v1.AiConfigRes, err error)
		// AiHistory 会话历史 (全量消息, 恢复对话界面; 思考过程不入历史)。
		// 工具步骤行以 role=tool + 解析后的步骤详情返回, 前端折叠渲染到其后紧邻的 assistant 气泡。
		AiHistory(ctx context.Context, in *v1.AiHistoryReq) (res *v1.AiHistoryRes, err error)
		// AiSessions 当前用户的历史会话列表 (左侧历史会话栏, 按最后活跃倒序)。
		AiSessions(ctx context.Context, in *v1.AiSessionsReq) (res *v1.AiSessionsRes, err error)
		// AiSessionDelete 删除当前用户的一个会话 (连同消息, 校验归属)。
		AiSessionDelete(ctx context.Context, in *v1.AiSessionDeleteReq) (res *v1.AiSessionDeleteRes, err error)
	}
)

var (
	localAi IAi
)

func Ai() IAi {
	if localAi == nil {
		panic("implement not found for interface IAi, forgot register?")
	}
	return localAi
}

func RegisterAi(i IAi) {
	localAi = i
}
