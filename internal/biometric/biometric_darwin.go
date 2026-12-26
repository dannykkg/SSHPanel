//go:build darwin

package biometric

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework Security -framework LocalAuthentication
#include <stdlib.h>
#import <Foundation/Foundation.h>
#import <Security/Security.h>
#import <LocalAuthentication/LocalAuthentication.h>

// bioAvailable: 1 = Touch ID usable; otherwise the (negative) LAError code.
static int bioAvailable(void) {
	@autoreleasepool {
		LAContext *c = [LAContext new];
		NSError *e = nil;
		if ([c canEvaluatePolicy:LAPolicyDeviceOwnerAuthenticationWithBiometrics error:&e]) return 1;
		return e ? (int)e.code : -1;
	}
}

static NSMutableDictionary *baseQuery(const char *svc, const char *acct, BOOL dp) {
	NSMutableDictionary *q = [@{
		(id)kSecClass: (id)kSecClassGenericPassword,
		(id)kSecAttrService: [NSString stringWithUTF8String:svc],
		(id)kSecAttrAccount: [NSString stringWithUTF8String:acct],
	} mutableCopy];
	if (dp) q[(id)kSecUseDataProtectionKeychain] = @YES;
	return q;
}

static void bioDelete(const char *svc, const char *acct) {
	@autoreleasepool {
		SecItemDelete((__bridge CFDictionaryRef)baseQuery(svc, acct, YES));
		SecItemDelete((__bridge CFDictionaryRef)baseQuery(svc, acct, NO));
	}
}

// bioStore saves the secret. Signed builds get a data-protection item that the
// OS itself guards with Touch ID (and drops when fingerprints change). Unsigned
// builds lack the entitlement (-34018) and fall back to the login keychain,
// readable only by this app, with Touch ID checked by bioLoad before reading.
// Returns 0 on success, 1 when the fallback was used, or the OSStatus.
static int bioStore(const char *svc, const char *acct, const void *data, int len) {
	@autoreleasepool {
		bioDelete(svc, acct);
		NSData *d = [NSData dataWithBytes:data length:(NSUInteger)len];
		CFErrorRef err = NULL;
		SecAccessControlRef ac = SecAccessControlCreateWithFlags(NULL,
			kSecAttrAccessibleWhenPasscodeSetThisDeviceOnly, kSecAccessControlBiometryCurrentSet, &err);
		if (ac != NULL) {
			NSMutableDictionary *q = baseQuery(svc, acct, YES);
			q[(id)kSecValueData] = d;
			q[(id)kSecAttrAccessControl] = (__bridge_transfer id)ac;
			OSStatus st = SecItemAdd((__bridge CFDictionaryRef)q, NULL);
			if (st == errSecSuccess) return 0;
			if (st != errSecMissingEntitlement) return (int)st;
		}
		NSMutableDictionary *q = baseQuery(svc, acct, NO);
		q[(id)kSecValueData] = d;
		q[(id)kSecAttrLabel] = @"SSHPanel Vault (Touch ID unlock)";
		OSStatus st = SecItemAdd((__bridge CFDictionaryRef)q, NULL);
		return st == errSecSuccess ? 1 : (int)st;
	}
}

static int bioExists(const char *svc, const char *acct) {
	@autoreleasepool {
		for (int dp = 1; dp >= 0; dp--) {
			NSMutableDictionary *q = baseQuery(svc, acct, dp);
			q[(id)kSecUseAuthenticationUI] = (id)kSecUseAuthenticationUISkip;
			OSStatus st = SecItemCopyMatching((__bridge CFDictionaryRef)q, NULL);
			if (st == errSecSuccess || st == errSecInteractionNotAllowed) return 1;
		}
		return 0;
	}
}

// bioLoad asks for Touch ID, then reads the secret. On success *out is a
// malloc'd buffer the caller must free. Returns 0, -1 (canceled/failed),
// -2 (not found) or another OSStatus.
static int bioLoad(const char *svc, const char *acct, const char *reason, void **out, int *outLen) {
	@autoreleasepool {
		LAContext *ctx = [LAContext new];
		ctx.localizedFallbackTitle = @"";
		__block BOOL ok = NO;
		dispatch_semaphore_t sem = dispatch_semaphore_create(0);
		[ctx evaluatePolicy:LAPolicyDeviceOwnerAuthenticationWithBiometrics
			localizedReason:[NSString stringWithUTF8String:reason]
			reply:^(BOOL success, NSError *error) { ok = success; dispatch_semaphore_signal(sem); }];
		dispatch_semaphore_wait(sem, DISPATCH_TIME_FOREVER);
		if (!ok) return -1;
		for (int dp = 1; dp >= 0; dp--) {
			NSMutableDictionary *q = baseQuery(svc, acct, dp);
			q[(id)kSecReturnData] = @YES;
			q[(id)kSecMatchLimit] = (id)kSecMatchLimitOne;
			if (dp) q[(id)kSecUseAuthenticationContext] = ctx;
			CFTypeRef res = NULL;
			OSStatus st = SecItemCopyMatching((__bridge CFDictionaryRef)q, &res);
			if (st == errSecItemNotFound) continue;
			if (st != errSecSuccess) return (int)st;
			NSData *d = (__bridge_transfer NSData *)res;
			*outLen = (int)d.length;
			*out = malloc(d.length > 0 ? d.length : 1);
			memcpy(*out, d.bytes, d.length);
			return 0;
		}
		return -2;
	}
}
*/
import "C"

import (
	"unsafe"

	"sshpanel/internal/apperr"
)

func cstr(s string) *C.char { return C.CString(s) }

// GetStatus reports whether Touch ID can be used and whether it is set up.
func GetStatus(dataDir string) Status {
	st := Status{Supported: true, Kind: "touchid"}
	code := int(C.bioAvailable())
	st.Available = code == 1
	switch code {
	case 1:
	case -7: // LAErrorBiometryNotEnrolled
		st.Reason = "not_enrolled"
	case -6, -12, -13: // NotAvailable, NotPaired, Disconnected
		st.Reason = "no_sensor"
	case -8:
		st.Reason = "locked_out"
	default:
		st.Reason = "unavailable"
	}
	svc, acct := cstr(service), cstr(account(dataDir))
	defer C.free(unsafe.Pointer(svc))
	defer C.free(unsafe.Pointer(acct))
	st.Enrolled = C.bioExists(svc, acct) == 1
	return st
}

// Enroll stores secret behind Touch ID for dataDir.
func Enroll(dataDir string, secret []byte) error {
	if len(secret) == 0 {
		return ErrUnsupported
	}
	if C.bioAvailable() != 1 {
		return ErrUnsupported
	}
	return storeSecret(dataDir, secret)
}

func storeSecret(dataDir string, secret []byte) error {
	svc, acct := cstr(service), cstr(account(dataDir))
	defer C.free(unsafe.Pointer(svc))
	defer C.free(unsafe.Pointer(acct))
	rc := C.bioStore(svc, acct, unsafe.Pointer(&secret[0]), C.int(len(secret)))
	if rc != 0 && rc != 1 {
		return apperr.New("biometric.keychain_failed", "the Keychain refused to store the secret (OSStatus {code})", "code", int(rc))
	}
	return nil
}

// Load asks for Touch ID and returns the stored secret. The caller must clear it.
func Load(dataDir, reason string) ([]byte, error) {
	svc, acct, rs := cstr(service), cstr(account(dataDir)), cstr(reason)
	defer C.free(unsafe.Pointer(svc))
	defer C.free(unsafe.Pointer(acct))
	defer C.free(unsafe.Pointer(rs))
	var out unsafe.Pointer
	var n C.int
	switch rc := C.bioLoad(svc, acct, rs, &out, &n); rc {
	case 0:
		b := C.GoBytes(out, n)
		C.memset(out, 0, C.size_t(n))
		C.free(out)
		return b, nil
	case -1:
		return nil, ErrCanceled
	case -2:
		return nil, ErrNotEnrolled
	default:
		return nil, apperr.New("biometric.keychain_failed", "the Keychain refused to store the secret (OSStatus {code})", "code", int(rc))
	}
}

// Remove deletes the stored secret.
func Remove(dataDir string) {
	svc, acct := cstr(service), cstr(account(dataDir))
	defer C.free(unsafe.Pointer(svc))
	defer C.free(unsafe.Pointer(acct))
	C.bioDelete(svc, acct)
}
