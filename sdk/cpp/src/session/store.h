#pragma once

/// @file store.h
/// @brief Where the device chain lives between runs, and its record: the same file, sealing and
/// JSON fields as the Go SDK, so a chain one SDK stored resumes in the other.

#include <cstdint>
#include <filesystem>
#include <memory>
#include <optional>
#include <string>
#include <string_view>

#include "session/error.h"

namespace hexlm {

/// Keeps the device chain between runs. The runtime calls it only while holding the instance
/// lock, so implementations need no locking of their own.
class Store {
 public:
  virtual ~Store() = default;
  /// Reads what was saved; found is false and the result ok when nothing is stored.
  virtual Error Load(std::string& data, bool& found) = 0;
  virtual Error Save(std::string_view data) = 0;
  /// Removes what was saved; removing nothing is not an error.
  virtual Error Delete() = 0;
};

/// The chain kept in <dir>\chain.bin, sealed with DPAPI for the current user with
/// "hexlm/chain/v1\0" + software_id as entropy, so only this user on this machine opens it.
/// Saves write beside the file and rename over it, so a crash never leaves half a chain.
std::unique_ptr<Store> NewFileStore(const std::filesystem::path& dir,
                                    std::string_view software_id);

/// What the store keeps. Session keys are never part of it.
struct ChainRecord {
  std::string key_id;
  std::string key;   ///< The reissue key that rebuilds the session.
  std::string kind;  ///< Identity mode the chain was opened with: account, one_card, hard_key, oauth.
  uint64_t grace_ms = 0;  ///< Offline window the server granted; zero allows no offline use.
  int64_t anchor_ms = 0;  ///< Server time of the last verified response, Unix ms.
  int64_t local_ms = 0;   ///< Local clock at the last check, Unix ms.
  int64_t offset_ms = 0;     ///< Server time minus local time when the anchor was taken.
  std::string rights;        ///< Last RightsSnapshot, marshaled; empty when there is none.
  bool rolled_back = false;  ///< Latched once offline rollback is detected until online bootstrap.
  std::string grace_grant;             ///< Server-signed GraceGrant protobuf bytes.
  std::string grace_grant_sig;         ///< 64-byte Ed25519 signature over grace_grant.
  std::string pending_reissue_key_id;  ///< Key ID of an in-flight ReissueReq awaiting completion.
  std::string pending_reissue_nonce;   ///< 16-byte nonce persisted before transmitting ReissueReq.
};

/// The record as JSON, field for field what the Go SDK writes.
std::string EncodeChain(const ChainRecord& record);
/// Reads the Go SDK's JSON. Returns false on malformed JSON or fields of the wrong type.
bool DecodeChain(std::string_view json, ChainRecord& out);

/// Loads the stored chain; out stays empty when none is stored or the stored one has no key.
Error LoadChain(Store& store, std::optional<ChainRecord>& out);
Error SaveChain(Store& store, const ChainRecord& record);

}
