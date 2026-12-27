#include <xmp.h>

// Keep the layout of xmp_frame_info private to libxmp.
int duration_ms(xmp_context player) {
    struct xmp_frame_info info;
    xmp_get_frame_info(player, &info);
    return info.total_time;
}
