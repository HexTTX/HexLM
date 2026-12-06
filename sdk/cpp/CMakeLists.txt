# HexLM C++ SDK. Windows only: cryptography is CNG, transport WinHTTP, storage DPAPI.
# Configure from a Visual Studio developer prompt of the target architecture (x64 or x86), or
# run build.cmd, which sets one up:
#
#   cmake --preset x64-release && cmake --build --preset x64-release && ctest --preset x64-release
#
# Products: hexlm.dll with its import library hexlm.lib (C interface, include/hexlm/hexlm.h),
# and hexlm_static.lib, the same C interface for hosts that link statically (HEXLM_STATIC).
cmake_minimum_required(VERSION 3.25)
project(hexlm_sdk VERSION 1.0.1 LANGUAGES CXX RC)

if(NOT WIN32 OR NOT MSVC)
  message(FATAL_ERROR "The HexLM C++ SDK builds with MSVC on Windows only.")
endif()

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
# Static CRT, so hosts load the SDK without installing the Visual C++ redistributable.
set(CMAKE_MSVC_RUNTIME_LIBRARY "MultiThreaded$<$<CONFIG:Debug>:Debug>")

option(HEXLM_ENABLE_SOFTDOG "Expose software key emulator in C ABI (tests/dev only)" OFF)

# What every target built from the core needs. The core and Monocypher are object libraries
# whose objects each product takes directly: linking object libraries through a static library
# would hand the same objects to its consumers a second time. System libraries are named by the
# sources that use them (#pragma comment), so a host linking the static library adds none.
add_library(hexlm_build INTERFACE)
target_include_directories(hexlm_build INTERFACE src include third_party/monocypher)
target_compile_definitions(hexlm_build INTERFACE
  WIN32_LEAN_AND_MEAN NOMINMAX UNICODE _UNICODE _WIN32_WINNT=0x0A00
  MONOCYPHER_CPP_NAMESPACE=hexlm_monocypher)
target_compile_options(hexlm_build INTERFACE
  $<$<COMPILE_LANGUAGE:CXX>:/permissive- /utf-8 /Zc:__cplusplus /EHsc>)
target_link_libraries(hexlm_build INTERFACE shell32 ole32)

# Monocypher verifies Ed25519. It is compiled as C++ inside its own namespace so a host that
# links its own copy gets no duplicate crypto_* symbols from the static library.
add_library(hexlm_monocypher OBJECT
  third_party/monocypher/monocypher.c
  third_party/monocypher/monocypher-ed25519.c)
set_source_files_properties(
  third_party/monocypher/monocypher.c
  third_party/monocypher/monocypher-ed25519.c
  PROPERTIES LANGUAGE CXX)
target_link_libraries(hexlm_monocypher PRIVATE hexlm_build)
# Upstream code, compiled as C++: its deliberate 64-to-32-bit narrowing is not ours to rewrite.
# MSVC 19.52 (VS 2026) x86 /O2 miscompiles Monocypher's Curve25519 scalar multiplication;
# cap 32-bit release builds of this vendored target at /O1 to avoid the codegen bug.
target_compile_options(hexlm_monocypher PRIVATE /W3 /wd4244 /guard:cf
  $<$<AND:$<CONFIG:Release>,$<EQUAL:${CMAKE_SIZEOF_VOID_P},4>>:/O1>)

add_library(hexlm_core OBJECT
  src/crypto/hpke.cpp
  src/crypto/keys.cpp
  src/crypto/primitives.cpp
  src/pb/term_pb.cpp
  src/pb/wire.cpp
  src/session/cancel.cpp
  src/session/certpin.cpp
  src/session/client.cpp
  src/session/codesign.cpp
  src/session/device.cpp
  src/session/flows.cpp
  src/session/frames.cpp
  src/session/shared_area.cpp
  src/session/store.cpp
  src/session/transport.cpp
  src/util/base64.cpp
  src/util/json.cpp
  src/util/text.cpp
  src/wire/frame.cpp)
target_link_libraries(hexlm_core PRIVATE hexlm_build)
target_compile_options(hexlm_core PRIVATE /W4 /WX /guard:cf)

set(HEXLM_CORE_OBJECTS $<TARGET_OBJECTS:hexlm_core> $<TARGET_OBJECTS:hexlm_monocypher>)

# The DLL carries a version resource; its numbers come from project(VERSION) above.
configure_file(src/capi/hexlm_version.h.in ${CMAKE_CURRENT_BINARY_DIR}/generated/hexlm_version.h)
add_library(hexlm SHARED
  src/capi/capi.cpp src/capi/hexlm.def src/capi/hexlm.rc ${HEXLM_CORE_OBJECTS})
target_link_libraries(hexlm PRIVATE hexlm_build)
target_include_directories(hexlm PRIVATE ${CMAKE_CURRENT_BINARY_DIR}/generated)
target_include_directories(hexlm INTERFACE include)
target_compile_definitions(hexlm PRIVATE HEXLM_BUILDING_DLL)
target_compile_options(hexlm PRIVATE $<$<COMPILE_LANGUAGE:CXX>:/W4 /WX /guard:cf>)
# Restrict dependent DLL loads to System32 (0x800) and opt into CFG, CET, ASLR, and DEP.
target_link_options(hexlm PRIVATE
  /DEPENDENTLOADFLAG:0x800 /GUARD:CF /CETCOMPAT /DYNAMICBASE /NXCOMPAT)

add_library(hexlm_static STATIC src/capi/capi.cpp ${HEXLM_CORE_OBJECTS})
target_link_libraries(hexlm_static PRIVATE hexlm_build)
target_include_directories(hexlm_static INTERFACE include)
target_compile_definitions(hexlm_static PUBLIC HEXLM_STATIC)
target_compile_options(hexlm_static PRIVATE /W4 /WX /guard:cf)

if(HEXLM_ENABLE_SOFTDOG)
  target_sources(hexlm PRIVATE src/session/softdog.cpp)
  target_compile_definitions(hexlm PRIVATE HEXLM_ENABLE_SOFTDOG=1)
  target_sources(hexlm_static PRIVATE src/session/softdog.cpp)
  target_compile_definitions(hexlm_static PRIVATE HEXLM_ENABLE_SOFTDOG=1)
endif()

enable_testing()
add_executable(hexlm_tests
  src/session/softdog.cpp
  tests/certpin_test.cpp
  tests/codesign_test.cpp
  tests/crypto_test.cpp
  tests/json_test.cpp
  tests/pb_test.cpp
  tests/session_test.cpp
  tests/test_main.cpp
  tests/vectors_test.cpp
  ${HEXLM_CORE_OBJECTS})
target_link_libraries(hexlm_tests PRIVATE hexlm_build)
target_compile_options(hexlm_tests PRIVATE /W4 /WX)
add_test(NAME hexlm_tests
         COMMAND hexlm_tests ${CMAKE_CURRENT_SOURCE_DIR}/../vectors)

# End-to-end tests run against the real terminal server, which the root Go module builds as a
# test-only program; without Go on the PATH they are skipped. The C interface tests go through
# hexlm.dll as a host would; the runtime tests and the harness use the core directly.
find_program(HEXLM_GO go)
if(HEXLM_GO)
  set(HEXLM_TEST_SERVER ${CMAKE_CURRENT_BINARY_DIR}/hexlm-testserver.exe)
  add_custom_target(hexlm_testserver ALL
    COMMAND ${HEXLM_GO} build -o ${HEXLM_TEST_SERVER} ./internal/sdktest/cmd/testserver
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}/../..
    BYPRODUCTS ${HEXLM_TEST_SERVER}
    COMMENT "Building the terminal test server"
    VERBATIM)
  add_executable(hexlm_e2e_tests
    src/session/softdog.cpp
    tests/capi_e2e_test.cpp
    tests/e2e_test.cpp
    tests/server_fixture.cpp
    tests/test_main.cpp
    ${HEXLM_CORE_OBJECTS})
  target_link_libraries(hexlm_e2e_tests PRIVATE hexlm_build hexlm)
  target_compile_options(hexlm_e2e_tests PRIVATE /W4 /WX)
  if(HEXLM_ENABLE_SOFTDOG)
    target_compile_definitions(hexlm_e2e_tests PRIVATE HEXLM_ENABLE_SOFTDOG=1)
  endif()
  add_dependencies(hexlm_e2e_tests hexlm_testserver)
  add_test(NAME hexlm_e2e_tests
           COMMAND hexlm_e2e_tests ${CMAKE_CURRENT_SOURCE_DIR}/../vectors)
  set_tests_properties(hexlm_e2e_tests PROPERTIES
    ENVIRONMENT "HEXLM_TEST_SERVER=${HEXLM_TEST_SERVER}"
    TIMEOUT 300)
else()
  message(WARNING "go not found: the end-to-end tests against the test server are skipped")
endif()
