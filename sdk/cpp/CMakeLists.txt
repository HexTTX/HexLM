cmake_minimum_required(VERSION 3.20)

project(HexLMCppSdk VERSION 0.1.0 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

add_library(hexmlm_sdk SHARED
    src/hexmlm_sdk.cpp
    src/client.cpp
    src/http_winhttp.cpp
    src/json_utils.cpp
    src/lightweight_crypto.cpp
    src/dynamic_crypto.cpp
    src/nonce.cpp
    src/sign.cpp
    src/static_support.cpp
)

target_include_directories(hexmlm_sdk
    PUBLIC
        ${CMAKE_CURRENT_SOURCE_DIR}/include
    PRIVATE
        ${CMAKE_CURRENT_SOURCE_DIR}/src
)

target_compile_definitions(hexmlm_sdk PRIVATE HEXLM_SDK_BUILD)

if(WIN32)
    target_link_libraries(hexmlm_sdk PRIVATE winhttp bcrypt)
endif()

add_executable(hexmlm_sdk_tests
    tests/sdk_tests.cpp
    src/client.cpp
    src/http_winhttp.cpp
    src/json_utils.cpp
    src/lightweight_crypto.cpp
    src/dynamic_crypto.cpp
    src/nonce.cpp
    src/sign.cpp
    src/static_support.cpp
)

target_include_directories(hexmlm_sdk_tests
    PRIVATE
        ${CMAKE_CURRENT_SOURCE_DIR}/include
        ${CMAKE_CURRENT_SOURCE_DIR}/src
)

target_link_libraries(hexmlm_sdk_tests PRIVATE hexmlm_sdk)

if(WIN32)
    target_link_libraries(hexmlm_sdk_tests PRIVATE winhttp bcrypt)
endif()

enable_testing()
add_test(NAME hexmlm_sdk_tests COMMAND hexmlm_sdk_tests)

add_executable(hexmlm_console_client
    examples/console_client/main.cpp
)

target_link_libraries(hexmlm_console_client PRIVATE hexmlm_sdk)
target_include_directories(hexmlm_console_client PRIVATE ${CMAKE_CURRENT_SOURCE_DIR}/include)

add_test(NAME hexmlm_console_smoke COMMAND hexmlm_console_client)
set_tests_properties(hexmlm_console_smoke PROPERTIES
    ENVIRONMENT "HEXLM_SMOKE_MODE=1"
    SKIP_RETURN_CODE 77
)

add_test(NAME hexmlm_console_dynamic_request_smoke COMMAND hexmlm_console_client)
set_tests_properties(hexmlm_console_dynamic_request_smoke PROPERTIES
    ENVIRONMENT "HEXLM_SMOKE_MODE=1;HEXLM_ENCRYPTION_MODE=dynamic;HEXLM_KEY_LIFECYCLE=request"
    SKIP_RETURN_CODE 77
)

add_test(NAME hexmlm_console_dynamic_session_smoke COMMAND hexmlm_console_client)
set_tests_properties(hexmlm_console_dynamic_session_smoke PROPERTIES
    ENVIRONMENT "HEXLM_SMOKE_MODE=1;HEXLM_ENCRYPTION_MODE=dynamic;HEXLM_KEY_LIFECYCLE=session"
    SKIP_RETURN_CODE 77
)
