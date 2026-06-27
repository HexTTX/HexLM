import json

def _get_json_value(json_str: str, path: str):
    """Navigate a dot-separated path into a JSON object."""
    try:
        obj = json.loads(json_str)
    except json.JSONDecodeError:
        return None
    parts = path.split(".")
    for part in parts:
        if "[" in part and part.endswith("]"):
            name, idx_str = part.split("[")
            idx = int(idx_str[:-1])
            if isinstance(obj, dict) and name in obj:
                obj = obj[name]
            if isinstance(obj, list) and idx < len(obj):
                obj = obj[idx]
            else:
                return None
        elif isinstance(obj, dict):
            obj = obj.get(part)
        else:
            return None
    return obj


def get_string(json_str: str, path: str, default: str = "") -> str:
    val = _get_json_value(json_str, path)
    return str(val) if isinstance(val, str) else default


def get_int(json_str: str, path: str, default: int = 0) -> int:
    val = _get_json_value(json_str, path)
    if isinstance(val, int):
        return val
    if isinstance(val, float):
        return int(val)
    return default


def get_int64(json_str: str, path: str, default: int = 0) -> int:
    return get_int(json_str, path, default)


def get_bool(json_str: str, path: str, default: bool = False) -> bool:
    val = _get_json_value(json_str, path)
    if isinstance(val, bool):
        return val
    if isinstance(val, int):
        return val != 0
    return default


def esc(value: str) -> str:
    """Basic JSON string escaping."""
    return value.replace("\\", "\\\\").replace("\"", "\\\"")
