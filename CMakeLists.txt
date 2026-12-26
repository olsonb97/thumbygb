cmake_minimum_required(VERSION 3.20)
set(PICO_BOARD pico)
set(PICO_NO_PICOTOOL 1)
include("$ENV{PICO_SDK_PATH}/external/pico_sdk_import.cmake")

project(ThumbyGB C CXX ASM)
pico_sdk_init()

# Restore identifies the firmware by its bytes, including SDK metadata.
add_compile_definitions(PICO_NO_BI_PROGRAM_BUILD_DATE=1)

set(THUMBY_PROFILE yellow CACHE STRING "Game profile to build")
set(PROFILE_DIR "${CMAKE_CURRENT_SOURCE_DIR}/profiles/${THUMBY_PROFILE}")
if(NOT THUMBY_PROFILE MATCHES "^[a-z][a-z0-9_-]*$" OR NOT EXISTS "${PROFILE_DIR}/firmware.cmake")
    message(FATAL_ERROR "Unknown ThumbyGB profile: ${THUMBY_PROFILE}")
endif()
include("${PROFILE_DIR}/firmware.cmake")

add_executable(ThumbyGB
    core/input.c
    core/machine.c
    core/pixels.c
    device/main.c
    device/display.c
    device/playback.c
    vendor/minigb_apu.c
    ${PROFILE_SOURCES}
)
target_include_directories(ThumbyGB PRIVATE core device "${PROFILE_DIR}" vendor)
target_link_libraries(ThumbyGB PRIVATE
    pico_stdlib pico_multicore pico_unique_id hardware_dma hardware_flash hardware_pwm hardware_spi hardware_sync
)
target_compile_definitions(ThumbyGB PRIVATE
    ENABLE_SOUND=1
    MINIGB_APU_AUDIO_FORMAT_S16SYS=1
    AUDIO_SAMPLE_RATE=11946
    PICO_STDIO_USB_STDOUT_TIMEOUT_US=250000
    PICO_STACK_SIZE=4096
    USBD_PRODUCT="ThumbyGB"
    PICO_STDIO_USB_ENABLE_RESET_VIA_BAUD_RATE=0
)

# The renderer shares SRAM with the emulator, guest memory and audio buffers.
target_compile_options(ThumbyGB PRIVATE -O3)
set_source_files_properties(core/pixels.c ${PROFILE_SOURCES} PROPERTIES COMPILE_OPTIONS "-Os")
pico_set_binary_type(ThumbyGB copy_to_ram)
pico_enable_stdio_usb(ThumbyGB 1)
pico_enable_stdio_uart(ThumbyGB 0)
pico_add_bin_output(ThumbyGB)

add_executable(ThumbyGBReadback device/readback.c)
target_include_directories(ThumbyGBReadback PRIVATE core)
target_link_libraries(ThumbyGBReadback PRIVATE pico_stdlib hardware_flash hardware_watchdog)
target_compile_definitions(ThumbyGBReadback PRIVATE
    USBD_PRODUCT="ThumbyGB Firmware Backup"
    PICO_STDIO_USB_ENABLE_RESET_VIA_BAUD_RATE=0
)
pico_set_binary_type(ThumbyGBReadback no_flash)
pico_enable_stdio_usb(ThumbyGBReadback 1)
pico_enable_stdio_uart(ThumbyGBReadback 0)
pico_add_bin_output(ThumbyGBReadback)
