# HexLM C++ SDK core. Windows only: cryptography is CNG, transport WinHTTP, storage DPAPI.
# Configure from a Visual Studio developer prompt of the target architecture (x64 or x86), or
# run build.cmd, which sets one up:
#
#   cmake --preset x64-release && cmake --build --preset x64-release && ctest --preset x64-release
cmake_minimum_required(VERSION 3.25)
project(hexlm_sdk VERSION 1.0.0 LANGUAGES CXX)

if(NOT WIN32 OR NOT MSVC)
  message(FATAL_ERROR "The HexLM C++ SDK builds with MSVC on Windows only.")
endif()

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
# Static CRT, so hosts load the SDK without installing the Visual C++ redistributable.
set(CMAKE_MSVC_RUNTIME_LIBRARY "MultiThreaded$<$<CONFIG:Debug>:Debug>")

# Monocypher verifies Ed25519. It is compiled as C++ inside its own namespace so a host that
# links its own copy gets no duplicate crypto_* symbols from the static library.
add_library(hexlm_monocypher OBJECT
  third_party/monocypher/monocypher.c
  third_party/monocypher/monocypher-ed25519.c)
set_source_files_properties(
  third_party/monocypher/monocypher.c
  third_party/monocypher/monocypher-ed25519.c
  PROPERTIES LANGUAGE CXX)
target_include_directories(hexlm_monocypher PUBLIC third_party/monocypher)
target_compile_definitions(hexlm_monocypher PUBLIC MONOCYPHER_CPP_NAMESPACE=hexlm_monocypher)
# Upstream code, compiled as C++: its deliberate 64-to-32-bit narrowing is not ours to rewrite.
target_compile_options(hexlm_monocypher PRIVATE /W3 /wd4244 /utf-8)

add_library(hexlm_core STATIC
  src/crypto/hpke.cpp
  src/crypto/keys.cpp
  src/crypto/primitives.cpp
  src/pb/term_pb.cpp
  src/pb/wire.cpp
  src/session/cancel.cpp
  src/session/client.cpp
  src/session/device.cpp
  src/session/frames.cpp
  src/session/shared_area.cpp
  src/session/store.cpp
  src/session/transport.cpp
  src/util/base64.cpp
  src/util/json.cpp
  src/util/text.cpp
  src/wire/frame.cpp)
target_include_directories(hexlm_core PUBLIC src)
target_link_libraries(hexlm_core PUBLIC hexlm_monocypher bcrypt crypt32 winhttp)
target_compile_definitions(hexlm_core PUBLIC
  WIN32_LEAN_AND_MEAN NOMINMAX UNICODE _UNICODE _WIN32_WINNT=0x0A00)
target_compile_options(hexlm_core PUBLIC /permissive- /utf-8 /Zc:__cplusplus /EHsc
                       PRIVATE /W4 /WX)

enable_testing()
add_executable(hexlm_tests
  tests/crypto_test.cpp
  tests/json_test.cpp
  tests/pb_test.cpp
  tests/session_test.cpp
  tests/test_main.cpp
  tests/vectors_test.cpp)
target_link_libraries(hexlm_tests PRIVATE hexlm_core)
target_compile_options(hexlm_tests PRIVATE /W4 /WX)
add_test(NAME hexlm_tests
         COMMAND hexlm_tests ${CMAKE_CURRENT_SOURCE_DIR}/../vectors)

# End-to-end tests run the runtime against the real terminal server, which the root Go module
# builds as a test-only program; without Go on the PATH they are skipped.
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
    tests/e2e_test.cpp
    tests/test_main.cpp)
  target_link_libraries(hexlm_e2e_tests PRIVATE hexlm_core)
  target_compile_options(hexlm_e2e_tests PRIVATE /W4 /WX)
  add_dependencies(hexlm_e2e_tests hexlm_testserver)
  add_test(NAME hexlm_e2e_tests
           COMMAND hexlm_e2e_tests ${CMAKE_CURRENT_SOURCE_DIR}/../vectors)
  set_tests_properties(hexlm_e2e_tests PROPERTIES
    ENVIRONMENT "HEXLM_TEST_SERVER=${HEXLM_TEST_SERVER}"
    TIMEOUT 300)
else()
  message(WARNING "go not found: the end-to-end tests against the test server are skipped")
endif()
