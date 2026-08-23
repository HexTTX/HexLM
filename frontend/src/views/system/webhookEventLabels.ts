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
    "payment.callback_failed": "支付回调处理失败",
    "payment.verify_failed": "支付验签失败",
    "payment.succeeded": "支付成功",
    "order.delivery_failed": "订单发货失败",
    "refund.exhausted": "退款重试耗尽",
    "reconciliation.mismatch": "支付对账异常",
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
