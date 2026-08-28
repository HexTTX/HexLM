import os, sys
sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
from xlm_runtime.models import XlmConfig, LoginRequest, AuthorizeRequest
from xlm_runtime.client import XlmClient

url = os.environ.get("XLM_BASE_URL", "http://localhost:8080")
app_id = os.environ.get("XLM_APP_ID", "")
device_id = os.environ.get("XLM_DEVICE_ID", "python-demo-001")
config = XlmConfig(base_url=url, app_id=app_id, device_id=device_id)
client = XlmClient(config)

result = client.get_config()
config_status = "OK" if result == 0 else f"FAIL ({client.last_error})"
print("GetConfig:", config_status)

username = os.environ.get("XLM_USERNAME", "")
password = os.environ.get("XLM_PASSWORD", "")
if not username or not password:
    print("Skip login")
    sys.exit(0)

result, balance = client.login_account(LoginRequest(username=username, password=password))
login_status = "OK" if result == 0 else f"FAIL ({client.last_error})"
print("Login:", login_status)
if result == 0:
    print(f"  time={balance.balance_time}, pts={balance.balance_points}")

result, decision = client.authorize(AuthorizeRequest(action="run"))
authorize_status = "FAIL"
if result == 0:
    authorize_status = f"allowed={decision.allowed}"
print("Authorize:", authorize_status)

result, heartbeat_status = client.heartbeat()
heartbeat_result = "OK" if result == 0 else f"FAIL ({client.last_error})"
print("Heartbeat:", heartbeat_result)
if result == 0:
    print(f"  status={heartbeat_status.session_status}, next={heartbeat_status.next_heartbeat}s")

client.logout()
print("Logout: OK")
