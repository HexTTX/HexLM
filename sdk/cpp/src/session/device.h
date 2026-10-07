#pragma once

/// @file device.h
/// @brief This machine's identifier for a software line and the SDK's default directory, both
/// derived exactly as the Go SDK derives them.

#include <filesystem>
#include <string>
#include <string_view>

#include "session/error.h"

namespace hexlm {

/// %LOCALAPPDATA%\HexLM\<software ID reduced by ObjectName>.
Error DefaultDir(std::string_view software_id, std::filesystem::path& out);

/// Hex of the first 16 bytes of SHA-256("hexlm/device/v1\0" + machine + "\0" + software_id),
/// where machine is the MachineGuid Windows writes at setup. Lines see different identifiers
/// for one machine, and reinstalling keeps it. Without a readable MachineGuid a random
/// identifier is made once and kept in <dir>\device.id.
Error DeviceId(std::string_view software_id, const std::filesystem::path& dir, std::string& out);

}
