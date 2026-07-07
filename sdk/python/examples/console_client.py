import os, sys
sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
from xlm_runtime.models import XlmConfig, LoginRequest, AuthorizeRequest
from xlm_runtime.client import XlmClient

url = os.environ.get("XLM_BASE_URL", "http://localhost:8080")
app_id = os.environ.get("XLM_APP_ID", "")
device_id = os.environ.get("XLM_DEVICE_ID", "python-demo-001")
config = XlmConfig(base_url=url, app_id=app_id, device_id=device_id)
client = XlmClient(config)

r = client.get_config()
print("GetConfig:", "OK" if r == 0 else f"FAIL ({client.last_error})")

username = os.environ.get("XLM_USERNAME", "")
password = os.environ.get("XLM_PASSWORD", "")
if not username or not password: print("Skip login"); sys.exit(0)

r,bal = client.login_account(LoginRequest(username=username, password=password))
print("Login:", "OK" if r == 0 else f"FAIL ({client.last_error})")
if r == 0: print(f"  time={bal.balance_time}, pts={bal.balance_points}")

r,dec = client.authorize(AuthorizeRequest(action="run"))
print("Authorize:", "OK" if r == 0 else f"FAIL" if r else f"allowed={dec.allowed}")

r,status = client.heartbeat()
print("Heartbeat:", "OK" if r == 0 else f"FAIL ({client.last_error})")
if r == 0: print(f"  status={status.session_status}, next={status.next_heartbeat}s")

client.logout()
print("Logout: OK")
