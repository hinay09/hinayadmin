-- ============================================================
-- TOTP 密钥加密落库 存量库一次性升级脚本
--
-- 背景: sys_user_totp.secret 原为 VARCHAR(64) 明文 Base32。启用
-- security.totpMasterKey 后密钥以 "v1:<base64(nonce+密文)>" 形式
-- AES-256-GCM 加密落库 (~83 字符), 列宽需扩至 128。
--
-- 说明:
--   1. 加宽列对存量明文行零影响 (明文仍可校验, 用户下次通过动态码
--      校验后由 logic/twofactor 自动回写为密文, 无需手工迁移数据);
--   2. MySQL 8.0 VARCHAR 加宽走 INSTANT, 秒级完成;
--   3. 执行完成后在 config.yaml 配置 security.totpMasterKey
--      (base64 编码 32 字节, openssl rand -base64 32) 并重启;
--   4. 密钥即根信任: 丢失 = 所有已绑定用户的两步验证永久失效,
--      请与 jwt.secret 同级保管, 不要提交进代码仓库。
--
-- 幂等: 重复执行无害 (MODIFY 同宽为空操作)。
-- ============================================================
SET NAMES utf8mb4 COLLATE utf8mb4_general_ci;
USE `hinay_admin`;

ALTER TABLE `sys_user_totp`
  MODIFY COLUMN `secret` VARCHAR(128) NOT NULL COMMENT 'TOTP 密钥(v1: 前缀=AES-GCM 密文(security.totpMasterKey), 无前缀=历史明文, 校验通过后自动迁移为密文)';
