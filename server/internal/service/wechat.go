// ================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// You can delete these comments if you wish manually maintain this interface file.
// ================================================================================

package service

import (
	"github.com/gogf/gf/v2/net/ghttp"
)

type (
	IWechat interface {
		// Callback 微信回调入口 (GET 验签 / POST 消息)。
		Callback(r *ghttp.Request)
	}
)

var (
	localWechat IWechat
)

func Wechat() IWechat {
	if localWechat == nil {
		panic("implement not found for interface IWechat, forgot register?")
	}
	return localWechat
}

func RegisterWechat(i IWechat) {
	localWechat = i
}
