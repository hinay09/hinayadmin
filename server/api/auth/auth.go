// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package auth

import (
	"context"

	"hinay.cn/admin/api/auth/v1"
)

type IAuthV1 interface {
	PublicKey(ctx context.Context, req *v1.PublicKeyReq) (res *v1.PublicKeyRes, err error)
	Captcha(ctx context.Context, req *v1.CaptchaReq) (res *v1.CaptchaRes, err error)
	Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error)
	Register(ctx context.Context, req *v1.RegisterReq) (res *v1.RegisterRes, err error)
	RegisterStatus(ctx context.Context, req *v1.RegisterStatusReq) (res *v1.RegisterStatusRes, err error)
	TenantInfo(ctx context.Context, req *v1.TenantInfoReq) (res *v1.TenantInfoRes, err error)
	TotpLogin(ctx context.Context, req *v1.TotpLoginReq) (res *v1.TotpLoginRes, err error)
	TotpSetup(ctx context.Context, req *v1.TotpSetupReq) (res *v1.TotpSetupRes, err error)
	TotpEnable(ctx context.Context, req *v1.TotpEnableReq) (res *v1.TotpEnableRes, err error)
	TotpDisable(ctx context.Context, req *v1.TotpDisableReq) (res *v1.TotpDisableRes, err error)
	Refresh(ctx context.Context, req *v1.RefreshReq) (res *v1.RefreshRes, err error)
	Logout(ctx context.Context, req *v1.LogoutReq) (res *v1.LogoutRes, err error)
	UserInfo(ctx context.Context, req *v1.UserInfoReq) (res *v1.UserInfoRes, err error)
	MenuTree(ctx context.Context, req *v1.MenuTreeReq) (res *v1.MenuTreeRes, err error)
	Profile(ctx context.Context, req *v1.ProfileReq) (res *v1.ProfileRes, err error)
	UpdateProfile(ctx context.Context, req *v1.UpdateProfileReq) (res *v1.UpdateProfileRes, err error)
	ChangePassword(ctx context.Context, req *v1.ChangePasswordReq) (res *v1.ChangePasswordRes, err error)
	UploadAvatar(ctx context.Context, req *v1.UploadAvatarReq) (res *v1.UploadAvatarRes, err error)
	ForgotSendCode(ctx context.Context, req *v1.ForgotSendCodeReq) (res *v1.ForgotSendCodeRes, err error)
	ForgotReset(ctx context.Context, req *v1.ForgotResetReq) (res *v1.ForgotResetRes, err error)
}
