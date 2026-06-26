#pragma once

namespace xlm {

// 在 SDK 初始化时调用，校验自身代码完整性
// 返回 true 表示代码未被篡改
bool verify_code_integrity();

}
