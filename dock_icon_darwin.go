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
static void disableMacAutoTextCorrection(void) {
	@autoreleasepool {
		NSUserDefaults *defaults = [NSUserDefaults standardUserDefaults];
		NSMutableDictionary *argDomain = [[defaults volatileDomainForName:NSArgumentDomain] mutableCopy];
		if (argDomain == nil) {
			argDomain = [NSMutableDictionary dictionary];
		}
		argDomain[@"NSAutomaticSpellingCorrectionEnabled"] = @NO;
		argDomain[@"NSAutomaticCapitalizationEnabled"] = @NO;
		argDomain[@"NSAutomaticQuoteSubstitutionEnabled"] = @NO;
		argDomain[@"NSAutomaticDashSubstitutionEnabled"] = @NO;
		argDomain[@"NSAutomaticPeriodSubstitutionEnabled"] = @NO;
		argDomain[@"NSAutomaticTextReplacementEnabled"] = @NO;
		argDomain[@"WebAutomaticSpellingCorrectionEnabled"] = @NO;
		argDomain[@"WebContinuousSpellCheckingEnabled"] = @NO;
		argDomain[@"WebAutomaticTextReplacementEnabled"] = @NO;
		[defaults setVolatileDomain:argDomain forName:NSArgumentDomain];
	}
}
static void sanitizeMacWindowAppearance(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			NSApplication *app = [NSApplication sharedApplication];
			for (NSWindow *win in [app windows]) {
				NSAppearance *ap = [win appearance];
				if (ap != nil && ([ap name] == nil || [[ap name] length] == 0)) {
					[win setAppearance:nil];
				}
			}
		}
	});
}
static int macAppIsHiddenC(void) {
	__block BOOL hidden = NO;
	if ([NSThread isMainThread]) {
		hidden = [NSApp isHidden];
	} else {
		dispatch_sync(dispatch_get_main_queue(), ^{
			hidden = [NSApp isHidden];
		});
	}
	return hidden ? 1 : 0;
}
*/
import "C"
import "unsafe"

func initMacPlatform() {
	C.disableMacAutoTextCorrection()
}

func sanitizeMacWindowAppearance() {
	C.sanitizeMacWindowAppearance()
}

func setDockIcon(iconPNG []byte) {
	if len(iconPNG) == 0 {
		return
	}
	C.setMacDockIcon(unsafe.Pointer(&iconPNG[0]), C.int(len(iconPNG)))
}

func macAppIsHidden() bool {
	return C.macAppIsHiddenC() == 1
}
