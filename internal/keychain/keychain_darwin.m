#import <Foundation/Foundation.h>
#import <LocalAuthentication/LocalAuthentication.h>
#import <Security/AuthSession.h>
#import <Security/Security.h>
#include "keychain_darwin.h"

static NSString *accessGroup(void) {
    SecTaskRef task = SecTaskCreateFromSelf(NULL);
    if (!task) return nil;
    id groups = CFBridgingRelease(SecTaskCopyValueForEntitlement(task, CFSTR("keychain-access-groups"), NULL));
    CFRelease(task);
    if (![groups isKindOfClass:[NSArray class]] || [groups count] != 1) return nil;
    id group = [groups firstObject];
    return [group isKindOfClass:[NSString class]] ? group : nil;
}

bool broker_in_user_session(void) {
    SessionAttributeBits attributes = 0;
    return SessionGetInfo(callerSecuritySession, NULL, &attributes) == errSecSuccess &&
        (attributes & sessionHasGraphicAccess) && !(attributes & sessionIsRoot);
}

@interface BrokerAuthentication : NSObject
@property (nonatomic, strong) LAContext *context;
@property (nonatomic, strong) NSMutableData *password;
@property (nonatomic, strong) NSString *group;
@end
@implementation BrokerAuthentication
@end

int32_t broker_context(bool presence, const void *password, size_t length, void **out) {
    @autoreleasepool {
        NSString *group = accessGroup();
        if (!group) return errSecMissingEntitlement;
        BrokerAuthentication *auth = [BrokerAuthentication new];
        auth.group = group;
        auth.context = [LAContext new];
        if (presence) {
            auth.context.localizedReason = @"unlock an isle of Agent Credentials Broker";
        } else {
            auth.context.interactionNotAllowed = YES;
            auth.password = [[NSMutableData alloc] initWithBytes:password length:length];
            if (![auth.context setCredential:auth.password type:LACredentialTypeApplicationPassword]) {
                [auth.context invalidate];
                [auth.password resetBytesInRange:NSMakeRange(0, auth.password.length)];
                return errSecNotAvailable;
            }
        }
        *out = (__bridge_retained void *)auth;
        return errSecSuccess;
    }
}

void broker_context_invalidate(void *handle) {
    @autoreleasepool {
        BrokerAuthentication *auth = (__bridge BrokerAuthentication *)handle;
        [auth.context invalidate];
    }
}

void broker_context_close(void *handle) {
    @autoreleasepool {
        BrokerAuthentication *auth = (__bridge_transfer BrokerAuthentication *)handle;
        [auth.context invalidate];
        [auth.password resetBytesInRange:NSMakeRange(0, auth.password.length)];
    }
}

static NSMutableDictionary *query(const char *service, const char *account, NSString *group, LAContext *context) {
    NSMutableDictionary *attrs = [@{
        (__bridge id)kSecClass: (__bridge id)kSecClassGenericPassword,
        (__bridge id)kSecUseDataProtectionKeychain: @YES,
        (__bridge id)kSecAttrSynchronizable: @NO,
        (__bridge id)kSecAttrAccessGroup: group,
        (__bridge id)kSecAttrService: @(service),
        (__bridge id)kSecUseAuthenticationContext: context,
    } mutableCopy];
    if (account) attrs[(__bridge id)kSecAttrAccount] = @(account);
    return attrs;
}

static bool exactName(id value, const char *name) {
    return [value isKindOfClass:[NSString class]] && [value compare:@(name) options:NSLiteralSearch] == NSOrderedSame;
}

static OSStatus copyData(NSData *data, broker_buffer *out) {
    if (!data) return errSecDecode;
    if (data.length == 0) return errSecSuccess;
    void *buf = malloc(data.length);
    if (!buf) return errSecAllocate;
    memcpy(buf, data.bytes, data.length);
    *out = (broker_buffer){buf, data.length};
    return errSecSuccess;
}

void broker_buffer_free(broker_buffer buffer) {
    if (buffer.bytes) {
        memset_s(buffer.bytes, buffer.length, 0, buffer.length);
        free(buffer.bytes);
    }
}

int32_t broker_item_read(void *handle, const char *service, const char *account, broker_buffer *out) {
    @autoreleasepool {
        BrokerAuthentication *auth = (__bridge BrokerAuthentication *)handle;
        NSMutableDictionary *attrs = query(service, account, auth.group, auth.context);
        attrs[(__bridge id)kSecReturnAttributes] = @YES;
        attrs[(__bridge id)kSecReturnData] = @YES;
        CFTypeRef result = NULL;
        OSStatus status = SecItemCopyMatching((__bridge CFDictionaryRef)attrs, &result);
        NSDictionary *item = CFBridgingRelease(result);
        if (status != errSecSuccess) return status;
        if (!exactName(item[(__bridge id)kSecAttrAccount], account) ||
            !exactName(item[(__bridge id)kSecAttrService], service)) return errSecItemNotFound;
        return copyData(item[(__bridge id)kSecValueData], out);
    }
}

int32_t broker_item_add(void *handle, const char *service, const char *account, const void *value, size_t length) {
    @autoreleasepool {
        BrokerAuthentication *auth = (__bridge BrokerAuthentication *)handle;
        NSString *group = auth ? auth.group : accessGroup();
        if (!group) return errSecMissingEntitlement;
        LAContext *context = auth ? auth.context : [LAContext new];
        context.interactionNotAllowed = YES;
        NSMutableDictionary *attrs = query(service, account, group, context);
        SecAccessControlRef control = SecAccessControlCreateWithFlags(NULL,
            kSecAttrAccessibleWhenUnlockedThisDeviceOnly,
            auth ? kSecAccessControlApplicationPassword : kSecAccessControlUserPresence, NULL);
        if (!control) return errSecParam;
        attrs[(__bridge id)kSecAttrAccessControl] = CFBridgingRelease(control);
        NSMutableData *data = [[NSMutableData alloc] initWithBytes:value length:length];
        attrs[(__bridge id)kSecValueData] = data;
        OSStatus status = SecItemAdd((__bridge CFDictionaryRef)attrs, NULL);
        [data resetBytesInRange:NSMakeRange(0, length)];
        if (!auth) [context invalidate];
        return status;
    }
}

int32_t broker_item_delete(const char *service, const char *account) {
    @autoreleasepool {
        NSString *group = accessGroup();
        if (!group) return errSecMissingEntitlement;
        LAContext *context = [LAContext new];
        context.interactionNotAllowed = YES;
        OSStatus status = SecItemDelete((__bridge CFDictionaryRef)query(service, account, group, context));
        [context invalidate];
        return status;
    }
}

int32_t broker_item_update(void *handle, const char *service, const char *account, const void *value, size_t length) {
    @autoreleasepool {
        BrokerAuthentication *auth = (__bridge BrokerAuthentication *)handle;
        NSDictionary *match = query(service, account, auth.group, auth.context);
        NSMutableData *data = [[NSMutableData alloc] initWithBytes:value length:length];
        // Change the value only, leaving the item's access control in place.
        NSDictionary *changes = @{(__bridge id)kSecValueData: data};
        OSStatus status = SecItemUpdate((__bridge CFDictionaryRef)match, (__bridge CFDictionaryRef)changes);
        [data resetBytesInRange:NSMakeRange(0, length)];
        return status;
    }
}

int32_t broker_item_list(void *handle, const char *service, broker_buffer *out) {
    @autoreleasepool {
        // macOS applies the item's access controls even to attributes-only queries.
        BrokerAuthentication *auth = (__bridge BrokerAuthentication *)handle;
        NSMutableDictionary *attrs = query(service, NULL, auth.group, auth.context);
        attrs[(__bridge id)kSecMatchLimit] = (__bridge id)kSecMatchLimitAll;
        attrs[(__bridge id)kSecReturnAttributes] = @YES;
        CFTypeRef result = NULL;
        OSStatus status = SecItemCopyMatching((__bridge CFDictionaryRef)attrs, &result);
        NSArray *items = CFBridgingRelease(result);
        if (status != errSecSuccess) return status;
        NSMutableArray *accounts = [NSMutableArray array];
        for (NSDictionary *item in items) {
            if (exactName(item[(__bridge id)kSecAttrService], service)) {
                [accounts addObject:item[(__bridge id)kSecAttrAccount]];
            }
        }
        return copyData([NSJSONSerialization dataWithJSONObject:accounts options:0 error:NULL], out);
    }
}
