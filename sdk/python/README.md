# XLM Python Runtime

HexLM 客户端 SDK 的 Python 实现。

## 16 个核心业务方法

| # | 方法 | 后端端点 | 需要 Session |
|---|---|---|---|
| 1 | `get_config` | `GET /public/client/config` | 否 |
| 2 | `register` | `POST /client/register` | 否 |
| 3 | `change_password` | `POST /client/change-password` | 否 |
| 4 | `reset_password` | `POST /client/reset/*` | 否 |
| 5 | `login_account` | `POST /client/login` | 否 |
| 6 | `authorize` | `POST /client/access/decision` | 是 |
| 7 | `ping` | `GET /ping` | 否 |
| 8 | `heartbeat` / `start_heartbeat` | `POST /client/heartbeat` | 是 |
| 9 | `recharge_card` | `POST /client/recharge` | 是 |
| 10 | `unbind_device` | `POST /client/unbind` | 是 |
| 11 | `logout` | `POST /client/logout` | 是 |
| 12 | `deduct_points` | `POST /client/deduct` | 是 |
| 13 | `cloud_read` | `GET /client/storage/:key` | 是 |
| 14 | `cloud_save` | `POST /client/storage` | 是 |
| 15 | `cloud_list` | `GET /client/storage` | 是 |

### 辅助方法

| 方法 | 说明 |
|---|---|
| `set_heartbeat_callback` / `start_heartbeat` / `stop_heartbeat` | 后台心跳 |
| `is_heartbeat_running` / `is_logged_in` | 状态查询 |
| `clear_session` / `cloud_del` | 会话清理 / 云端删除 |

## 设计理念

```python
from xlm_runtime.models import XlmConfig
from xlm_runtime.client import XlmClient

config = XlmConfig(base_url="http://localhost:8000", app_id="your-app", device_id="demo-001")
client = XlmClient(config)
client.get_config()  # 自动获取加密参数

# 登录
result, balance = client.login_account(LoginRequest(username="user", password="pass"))

# 授权
result, decision = client.authorize(AuthorizeRequest(action="run"))
```

## 安装依赖

```bash
pip install cryptography  # Static/Dynamic 加密所需
```

## 运行测试

```bash
cd sdk/python
python -c "import sys; sys.path.insert(0,'.'); exec(open('tests/test_client.py').read())"
```

## 项目结构

```
sdk/python/
├── xlm_runtime/
│   ├── client.py          # 主实现
│   ├── models.py          # 数据模型
│   ├── keystore.py        # XOR 密钥保护
│   ├── sign.py            # HMAC-SHA256 签名
│   ├── transport.py       # HTTP 传输
│   ├── json_helper.py     # JSON 路径提取
│   └── crypto/
│       ├── lightweight.py # Blake3 XOR 加密
│       ├── static_crypto.py   # X25519 + AES-GCM
│       └── dynamic_crypto.py  # X25519 + AES-GCM
├── tests/
└── examples/
```
