#pragma once

/// @file softdog.h
/// @brief A hardware key in software, for development and tests: it holds a private key of its
/// key version and signs the way a dog does, as the Go SDK's termclient.SoftDog.

#include <memory>
#include <string>
#include <string_view>

#include "session/client.h"
#include "session/error.h"

namespace hexlm {

/// Makes a soft dog. key_ver is "ed25519" or "p256". An Ed25519 dog takes a 32-byte seed, so a
/// test and a seeded database agree on it; an empty seed draws a random key. A P-256 dog is
/// always random. Its public key is hex: the raw Ed25519 key, or the compressed P-256 point.
Error NewSoftDog(std::string_view key_ver, std::string_view seed, std::shared_ptr<Dog>& out);

}
