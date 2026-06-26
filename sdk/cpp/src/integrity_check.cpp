#include "integrity_check.hpp"
#include "sign.hpp"

#if defined(_WIN32) && defined(XLM_INTEGRITY_CHECK)
#include <windows.h>
#endif

#include <cstring>
#include <string>
#include <vector>

namespace xlm {

#if defined(_WIN32) && defined(XLM_INTEGRITY_CHECK)
static const char s_builtin_hash[65] = "0000000000000000000000000000000000000000000000000000000000000000";
#endif

bool verify_code_integrity() {
#if !defined(_WIN32) || !defined(XLM_INTEGRITY_CHECK)
    return true;
#else
    HMODULE hMod = GetModuleHandleW(nullptr);
    if (!hMod) return false;

    auto* dos = (IMAGE_DOS_HEADER*)hMod;
    if (dos->e_magic != IMAGE_DOS_SIGNATURE) return false;

    auto* nt = (IMAGE_NT_HEADERS*)((uint8_t*)hMod + dos->e_lfanew);
    if (nt->Signature != IMAGE_NT_SIGNATURE) return false;

    auto* sect = IMAGE_FIRST_SECTION(nt);
    IMAGE_SECTION_HEADER* text_sect = nullptr;
    for (WORD i = 0; i < nt->FileHeader.NumberOfSections; i++) {
        if (memcmp(sect[i].Name, ".text", 5) == 0) {
            text_sect = &sect[i];
            break;
        }
    }
    if (!text_sect) return false;

    const uint8_t* text_start = (const uint8_t*)hMod + text_sect->VirtualAddress;
    DWORD text_size = text_sect->SizeOfRawData;
    if (text_size == 0) return false;

    std::string hash = hmac_sha256_hex(
        std::string((const char*)text_start, text_size),
        "xlm_runtime_integrity"
    );

    return hash == std::string(s_builtin_hash);
#endif
}

} // namespace xlm
