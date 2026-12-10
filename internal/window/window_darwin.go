//go:build darwin

package window

/*
#cgo LDFLAGS: -framework CoreGraphics -framework Foundation
#include <CoreGraphics/CoreGraphics.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
	int pid;
	char owner[256];
	char title[512];
	double x, y, w, h;
	unsigned int display_id;
} ac_window_info;

typedef struct {
	double x, y, w, h;
} ac_rect;

static void ac_cfstr(CFStringRef s, char *buf, size_t n) {
	buf[0] = '\0';
	if (s == NULL) return;
	if (!CFStringGetCString(s, buf, (CFIndex)n, kCFStringEncodingUTF8)) {
		buf[0] = '\0';
	}
}

static int ac_list_windows(ac_window_info **out) {
	*out = NULL;
	CFArrayRef arr = CGWindowListCopyWindowInfo(
		kCGWindowListOptionOnScreenOnly | kCGWindowListExcludeDesktopElements,
		kCGNullWindowID);
	if (arr == NULL) return 0;
	CFIndex n = CFArrayGetCount(arr);
	if (n <= 0) { CFRelease(arr); return 0; }
	ac_window_info *buf = calloc((size_t)n, sizeof(ac_window_info));
	if (buf == NULL) { CFRelease(arr); return 0; }
	int k = 0;
	for (CFIndex i = 0; i < n; i++) {
		CFDictionaryRef d = (CFDictionaryRef)CFArrayGetValueAtIndex(arr, i);
		if (d == NULL) continue;

		int layer = 0;
		CFNumberRef layerRef = CFDictionaryGetValue(d, kCGWindowLayer);
		if (layerRef != NULL) CFNumberGetValue(layerRef, kCFNumberIntType, &layer);
		if (layer != 0) continue;

		CGRect r = CGRectZero;
		CFDictionaryRef b = CFDictionaryGetValue(d, kCGWindowBounds);
		if (b == NULL || !CGRectMakeWithDictionaryRepresentation(b, &r)) continue;
		if (r.size.width <= 1 || r.size.height <= 1) continue;

		ac_window_info *it = &buf[k];
		CFNumberRef pidRef = CFDictionaryGetValue(d, kCGWindowOwnerPID);
		if (pidRef != NULL) CFNumberGetValue(pidRef, kCFNumberIntType, &it->pid);
		ac_cfstr((CFStringRef)CFDictionaryGetValue(d, kCGWindowOwnerName), it->owner, sizeof(it->owner));
		ac_cfstr((CFStringRef)CFDictionaryGetValue(d, kCGWindowName), it->title, sizeof(it->title));
		it->x = r.origin.x;
		it->y = r.origin.y;
		it->w = r.size.width;
		it->h = r.size.height;

		CGDirectDisplayID disp = 0;
		uint32_t count = 0;
		if (CGGetDisplaysWithRect(r, 1, &disp, &count) == kCGErrorSuccess && count > 0) {
			it->display_id = (unsigned int)disp;
		} else {
			it->display_id = (unsigned int)CGMainDisplayID();
		}
		k++;
	}
	CFRelease(arr);
	*out = buf;
	return k;
}

static void ac_free_windows(ac_window_info *p) { free(p); }

static ac_rect ac_display_bounds(unsigned int display_id) {
	CGRect r = CGDisplayBounds((CGDirectDisplayID)display_id);
	ac_rect out = { r.origin.x, r.origin.y, r.size.width, r.size.height };
	return out;
}
*/
import "C"

import (
	"fmt"
	"math"
	"unsafe"
)

// List 返回前台到后台顺序的可见普通窗口（layer 0）。
// 窗口标题在没有屏幕录制权限时可能为空，但应用名仍然可用。
func List() ([]Info, error) {
	var cptr *C.ac_window_info
	n := int(C.ac_list_windows(&cptr))
	if cptr == nil || n <= 0 {
		return nil, nil
	}
	defer C.ac_free_windows(cptr)

	raw := unsafe.Slice((*C.ac_window_info)(unsafe.Pointer(cptr)), n)
	infos := make([]Info, 0, n)
	for i := range raw {
		it := &raw[i]
		owner := C.GoString(&it.owner[0])
		if owner == "" {
			continue
		}
		infos = append(infos, Info{
			PID:   int(it.pid),
			Owner: owner,
			Title: C.GoString(&it.title[0]),
			Bounds: Rect{
				X: int(math.Round(float64(it.x))),
				Y: int(math.Round(float64(it.y))),
				W: int(math.Round(float64(it.w))),
				H: int(math.Round(float64(it.h))),
			},
			DisplayID: uint32(it.display_id),
		})
	}
	return infos, nil
}

// DisplayBounds 返回指定显示器的全局边界。
func DisplayBounds(displayID uint32) (Rect, error) {
	r := C.ac_display_bounds(C.uint(displayID))
	rect := Rect{
		X: int(math.Round(float64(r.x))),
		Y: int(math.Round(float64(r.y))),
		W: int(math.Round(float64(r.w))),
		H: int(math.Round(float64(r.h))),
	}
	if rect.Empty() {
		return Rect{}, fmt.Errorf("无法获取显示器 %d 的边界", displayID)
	}
	return rect, nil
}
