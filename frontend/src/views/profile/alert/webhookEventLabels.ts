/******************************************************************************
 *  File: frontend/src/views/profile/alert/webhookEventLabels.ts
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
    "auth.agent_login_failed": "游商登录失败过多",
    "auth.token_abuse": "Token 异常请求",
    "auth.disabled_account_login": "停用账号尝试登录",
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
    "system.app_file_cleanup_failed": "应用文件清理失败",
    "system.circuit_break_trip": "共享状态熔断",
    "system.data_host_split": "托管目录不一致",
    "runtime.database_pool": "数据库连接池吃紧",
    "runtime.sqlite_capacity": "SQLite 容量告急",
    "runtime.sqlite_write_backpressure": "SQLite 写入排队",
    "webhook.queue_overflow": "出站事件丢弃",
    "system.webhook_test": "渠道测试",
    "user.disabled": "后台账号已停用",
};

export const formatWebhookEventType = (eventType?: string | null) => {
    const normalizedEventType = String(eventType ?? "").trim();
    if (!normalizedEventType) return "未知事件";
    return webhookEventTypeLabels[normalizedEventType] ?? normalizedEventType;
};
