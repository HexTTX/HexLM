cmake_minimum_required(VERSION 3.20)
project(XLMRuntime VERSION 0.1.0 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

set(XLM_SOURCES
    src/version.rc
    src/xlm_runtime.cpp
    src/client.cpp
    src/http_winhttp.cpp
    src/json_utils.cpp
    src/lightweight_crypto.cpp
    src/dynamic_crypto.cpp
    src/nonce.cpp
    src/sign.cpp
    src/static_support.cpp
    src/integrity_check.cpp
)

# === 共享库 (DLL + import lib) ===
add_library(xlm_runtime SHARED ${XLM_SOURCES})
target_include_directories(xlm_runtime
    PUBLIC ${CMAKE_CURRENT_SOURCE_DIR}/include
    PRIVATE ${CMAKE_CURRENT_SOURCE_DIR}/src
)
target_compile_definitions(xlm_runtime PRIVATE XLM_RUNTIME_BUILD XLM_INTEGRITY_CHECK)

# Post-build: inject integrity hash into DLL
set(PATCH_SCRIPT ${CMAKE_CURRENT_SOURCE_DIR}/scripts/patch_integrity_hash.py)
add_custom_command(TARGET xlm_runtime POST_BUILD
    COMMAND "${CMAKE_CXX_COMPILER}" /nologo /EP /TP ${CMAKE_CURRENT_SOURCE_DIR}/src/integrity_check.cpp 2>nul > nul || echo "patching..."
    COMMAND "D:/Program Files/Python/Python312/python.exe" "${PATCH_SCRIPT}" "$<TARGET_FILE:xlm_runtime>"
    COMMENT "Injecting .text integrity hash..."
)
if(WIN32)
    target_link_libraries(xlm_runtime PRIVATE winhttp bcrypt)
endif()

# === 静态库 (静态链接) ===
add_library(xlm_runtime_static STATIC ${XLM_SOURCES})
target_include_directories(xlm_runtime_static
    PUBLIC ${CMAKE_CURRENT_SOURCE_DIR}/include
    PRIVATE ${CMAKE_CURRENT_SOURCE_DIR}/src
)
target_compile_definitions(xlm_runtime_static PUBLIC XLM_STATIC_LIB)
target_compile_definitions(xlm_runtime_static PRIVATE XLM_RUNTIME_BUILD)
if(WIN32)
    target_link_libraries(xlm_runtime_static PRIVATE winhttp bcrypt)
endif()
set_target_properties(xlm_runtime_static PROPERTIES OUTPUT_NAME "xlm_runtime_static")

# === 测试 ===
enable_testing()

add_executable(xlm_runtime_tests
    tests/sdk_tests.cpp
    ${XLM_SOURCES}
)
target_include_directories(xlm_runtime_tests
    PRIVATE
        ${CMAKE_CURRENT_SOURCE_DIR}/include
        ${CMAKE_CURRENT_SOURCE_DIR}/src
)
target_compile_definitions(xlm_runtime_tests PRIVATE XLM_STATIC_LIB)

# Tests link against static lib to avoid needing the DLL at test time
target_link_libraries(xlm_runtime_tests PRIVATE xlm_runtime_static winhttp bcrypt ws2_32)
add_test(NAME xlm_runtime_tests COMMAND xlm_runtime_tests)

# === 控制台示例 ===
add_executable(xlm_console_client
    examples/console_client/main.cpp
)
target_compile_definitions(xlm_console_client PRIVATE XLM_STATIC_LIB)
target_link_libraries(xlm_console_client PRIVATE xlm_runtime_static winhttp bcrypt)
target_include_directories(xlm_console_client PRIVATE ${CMAKE_CURRENT_SOURCE_DIR}/include)

add_test(NAME xlm_console_smoke COMMAND xlm_console_client)
set_tests_properties(xlm_console_smoke PROPERTIES
    ENVIRONMENT "HEXLM_SMOKE_MODE=1"
    SKIP_RETURN_CODE 77
)
add_test(NAME xlm_console_dynamic_request_smoke COMMAND xlm_console_client)
set_tests_properties(xlm_console_dynamic_request_smoke PROPERTIES
    ENVIRONMENT "HEXLM_SMOKE_MODE=1;HEXLM_ENCRYPTION_MODE=dynamic;HEXLM_KEY_LIFECYCLE=request"
    SKIP_RETURN_CODE 77
)
add_test(NAME xlm_console_dynamic_session_smoke COMMAND xlm_console_client)
set_tests_properties(xlm_console_dynamic_session_smoke PROPERTIES
    ENVIRONMENT "HEXLM_SMOKE_MODE=1;HEXLM_ENCRYPTION_MODE=dynamic;HEXLM_KEY_LIFECYCLE=session"
    SKIP_RETURN_CODE 77
)
