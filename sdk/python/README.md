# XLM Python Runtime

这是 HexLM 客户端 SDK 的 Python 实现，支持 Python 3.11+。

## 16 个核心业务方法

| # | 方法 | 函数 | 后端端点 | 需要 Session |
|---|---|---|---|---|
| 1 | 获取配置 | get_config | GET /public/client/config | 否 |
| 2 | 用户注册 | register | POST /client/register | 否 |
| 3 | 密码修改 | change_password | POST /client/change-password | 否 |
| 4 | 密码重置 | reset_password | POST /client/reset/* | 否 |
| 5 | 用户登录 | login_account | POST /client/login | 否 |
| 6 | 授权验证 | authorize | POST /client/access/decision | 是 |
| 7 | Ping 测试 | ping | GET /ping | 否 |
| 8 | 心跳守护 | heartbeat / start_heartbeat | POST /client/heartbeat | 是 |
| 9 | 用户充值 | recharge_card | POST /client/recharge | 是 |
| 10 | 解绑当前 | unbind_device | POST /client/unbind | 是 |
| 11 | 退出登录 | logout | POST /client/logout | 是 |
| 12 | 扣减点数 | deduct_points | POST /client/deduct | 是 |
| 13 | 云端读取 | cloud_read | GET /client/storage/:key | 是 |
| 14 | 云端保存 | cloud_save | POST /client/storage | 是 |
| 15 | 云端列表 | cloud_list | GET /client/storage | 是 |

### 辅助方法

| 方法 | 说明 |
|---|---|
| XlmClient() / del | SDK 生命周期 |
| set_heartbeat_callback / start_heartbeat / stop_heartbeat | 后台心跳线程管理 |
| is_heartbeat_running / is_logged_in | 状态查询 |

> 心跳接口只返回 `server_time`、`session_status` 和 `next_heartbeat`。余额刷新请使用登录、授权决策、充值或扣点相关接口。

| clear_session | 清除本地会话 |
| cloud_del | 云端删除 |

## 设计理念：配置发现优先

```python
from xlm_runtime.models import XlmConfig
from xlm_runtime.client import XlmClient
config = XlmConfig(base_url="http://localhost:8000", app_id="your-app", device_id="demo-001")
client = XlmClient(config)
client.get_config()  # 自动获取加密参数
result, balance = client.login_account(LoginRequest(username="user", password="pass"))
result, decision = client.authorize(AuthorizeRequest(action="run"))
```

同一 `XlmClient` 实例上的并发 `get_config()` 调用会复用正在进行的请求；请求结束后再次调用仍会向服务端刷新配置。

## 当前支持的加密模式

| 模式 | 加密算法 | 密钥来源 |
|---|---|---|
| plain / stone | 无加密 | - |
| lightweight | Blake3 derive-key + XOR | 宿主预置 version_key；GetConfig 不返回 version_key |
| static | X25519 + AES-128-GCM | GetConfig 获取 consult_key |
| dynamic | X25519 + AES-128-GCM | GetConfig 获取 consult_key |

## 目录结构

```
sdk/python/
  xlm_runtime/
    client.py        # 主实现
    models.py        # 数据模型
    keystore.py      # 密钥保护
    sign.py          # Blake3 请求签名；sign_key 由宿主预置
    transport.py     # HTTP 传输
    json_helper.py   # JSON 工具
    crypto/          # 加密模块
  tests/test_client.py
  examples/console_client.py
```

## 构建与测试

```bash
pip install cryptography blake3
cd sdk/python && python tests/test_client.py
```

## 示例

```bash
export XLM_BASE_URL=http://localhost:8000
export XLM_APP_ID=your-app
export XLM_USERNAME=user
export XLM_PASSWORD=pass
python examples/console_client.py
```



## sign_key / version_key 分发

`sign_key` 用于生成 `X-Sign`，`version_key` 用于 lightweight 加解密和配置签名校验。二者都属于客户端秘密，不从 `/public/client/config` 的公共响应中默认下发。宿主应通过安装包、环境变量或安全配置预置到 `XlmConfig`。`get_config()` 只拉取 `encryption_mode`、`consult_key`、计费模式、心跳间隔等公开配置；如果兼容旧服务端返回了 `data.sign_key` / `data.version_key`，SDK 会读取，但新集成不应依赖该行为。

## 配置签名 v1

`config_signature` v1 仅校验 `encryption_mode|consult_key|billing_mode`。SDK 只有在宿主预置 `version_key` 时验证该值；签名缺失或未预置 version_key 的配置不能视为已验证。version_key 随客户端分发，因此 v1 不提供抵抗密钥提取后的全配置不可伪造性。
