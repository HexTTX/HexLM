cmake_minimum_required(VERSION 3.20)

project(XLMRuntime VERSION 0.1.0 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

add_library(xlm_runtime SHARED
    src/xlm_runtime.cpp
    src/client.cpp
    src/http_winhttp.cpp
    src/json_utils.cpp
    src/lightweight_crypto.cpp
    src/dynamic_crypto.cpp
    src/nonce.cpp
    src/sign.cpp
    src/static_support.cpp
)

target_include_directories(xlm_runtime
    PUBLIC
        ${CMAKE_CURRENT_SOURCE_DIR}/include
    PRIVATE
        ${CMAKE_CURRENT_SOURCE_DIR}/src
)

target_compile_definitions(xlm_runtime PRIVATE XLM_RUNTIME_BUILD)

if(WIN32)
    target_link_libraries(xlm_runtime PRIVATE winhttp bcrypt)
endif()

add_executable(xlm_runtime_tests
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

target_include_directories(xlm_runtime_tests
    PRIVATE
        ${CMAKE_CURRENT_SOURCE_DIR}/include
        ${CMAKE_CURRENT_SOURCE_DIR}/src
)

target_link_libraries(xlm_runtime_tests PRIVATE xlm_runtime)

if(WIN32)
    target_link_libraries(xlm_runtime_tests PRIVATE winhttp bcrypt)
endif()

enable_testing()
add_test(NAME xlm_runtime_tests COMMAND xlm_runtime_tests)

add_executable(xlm_console_client
    examples/console_client/main.cpp
)

target_link_libraries(xlm_console_client PRIVATE xlm_runtime)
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
