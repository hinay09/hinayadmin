// Package attemptx 原子试错额度: 消除"先 GET 查计数、再 INCR 记账"的 TOCTOU 竞态。
//
// 背景: 登录失败锁定等按计数拒绝的保护, 若检查与记账分离, 并发请求可全部通过
// 检查后各自记账 —— N 并发即可在窗口内多试 N 次。本包改为 INCR 预占额度:
// 计数本身即资格, 返回值 > 上限即拒绝, 并发请求各自消耗独立序号, 无法超额。
package attemptx

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
)

// Acquire 原子预占一次尝试额度, 返回本次序号 (1 起); > 上限即视为已锁定。
// n==1 时设置统计窗口 TTL —— INCR 原子, 并发下首个请求序号必为 1, TTL 只会被设置一次。
// 预占即消费: 调用方若因"非试错"原因 (验证码错误/租户无效等前置拒绝) 中断,
// 应 Refund 归还, 保持"额度只统计真实试错"的语义。
func Acquire(ctx context.Context, key string, windowSec int64) (int64, error) {
	n, err := g.Redis().GroupString().Incr(ctx, key)
	if err != nil {
		return 0, err
	}
	if n == 1 {
		_, _ = g.Redis().GroupGeneric().Expire(ctx, key, windowSec)
	}
	return n, nil
}

// Refund 归还一次预占额度 (见 Acquire 注释)。竞态边角: 窗口恰好在预占与归还
// 之间过期时, Decr 会产生无 TTL 的负值键, 后续 INCR 自然回正并重新设置 TTL,
// 仅在该窗口边界上略微宽松, 不影响锁定语义。
func Refund(ctx context.Context, key string) {
	_, _ = g.Redis().GroupString().Decr(ctx, key)
}
