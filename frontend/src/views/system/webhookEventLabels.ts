/******************************************************************************
 *  File: frontend/src/views/system/webhookEventLabels.ts
 *  Description: Frontend module for webhookEventLabels, exporting formatWebhookEventType
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-07
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

const webhookEventTypeLabels: Record<string, string> = {
    "auth.admin_login_failed": "管理员登录失败过多",
    "auth.agent_login_failed": "代理登录失败过多",
    "auth.token_abuse": "Token 异常请求",
    "auth.disabled_account_login": "停用账号尝试登录",
    "auth.client_login_locked": "客户端用户被锁定",
    "payment.verify_failed": "收款回调验签失败",
    "payment.case_opened": "收款差异待处理",
    "payment.merchant_config_changed": "收款配置变更",
    "payment.recon_failed": "对账没对完",
    "payment.recon_closed": "对账关单",
    "refund.requested": "收到退款申请",
    "refund.failed": "退款失败",
    "order.unpaid": "后台单该催收",
    "system.alert": "系统通用告警",
    "system.scheduler_panic": "定时任务异常",
    "system.slow_query": "慢查询",
    "system.rate_limited": "触发限流阈值",
    "system.script_error": "脚本错误上报",
    "system.webhook_test": "钩子测试",
    "user.registered": "用户注册成功",
    "user.disabled": "用户已停用",
};

export const formatWebhookEventType = (eventType?: string | null) => {
    const normalizedEventType = String(eventType ?? "").trim();
    if (!normalizedEventType) return "未知事件";
    return webhookEventTypeLabels[normalizedEventType] ?? normalizedEventType;
};
