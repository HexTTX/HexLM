import json

def _get_json_value(json_str: str, path: str):
    """Navigate a dot-separated path into a JSON object."""
    try:
        obj = json.loads(json_str)
    except json.JSONDecodeError:
        return None
    for part in path.split("."):
        obj = _read_path_part(obj, part)
        if obj is None:
            return None
    return obj


def _read_path_part(value, part):
    if "[" in part and part.endswith("]"):
        name, index_text = part[:-1].split("[", 1)
        try:
            index = int(index_text)
        except ValueError:
            return None
        if isinstance(value, dict):
            value = value.get(name)
        if isinstance(value, list) and index < len(value):
            return value[index]
        return None
    if isinstance(value, dict):
        return value.get(part)
    return None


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
