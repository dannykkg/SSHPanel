//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

static void setMacDockIcon(const void *bytes, int length) {
	if (bytes == NULL || length <= 0) {
		return;
	}
	NSData *data = [NSData dataWithBytes:bytes length:(NSUInteger)length];
	dispatch_async(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			NSImage *img = [[NSImage alloc] initWithData:data];
			if (img != nil) {
				[[NSApplication sharedApplication] setApplicationIconImage:img];
			}
		}
	});
}
*/
import "C"
import "unsafe"

func setDockIcon(iconPNG []byte) {
	if len(iconPNG) == 0 {
		return
	}
	C.setMacDockIcon(unsafe.Pointer(&iconPNG[0]), C.int(len(iconPNG)))
}
